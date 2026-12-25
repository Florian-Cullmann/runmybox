package main

import (
	"crypto/rand"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// This policy and the sessions it governs share sessions.mu. Usernames are
// immutable and never recycled. Only generated IDs are used for folder paths.
type directory struct {
	data           *os.Root
	store          *accountStore
	onFailure      func()
	readSharedNote func(string) (string, error)
	users          map[string]*account
	groups         []group
	revision       int
}

type folder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Private bool   `json:"private"`
}

type group struct {
	Folder  folder   `json:"folder"`
	Members []string `json:"members"`
}

type userInfo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Admin  bool   `json:"admin"`
}

type overview struct {
	User     string     `json:"user"`
	Folders  []folder   `json:"folders"`
	Revision int        `json:"revision,omitempty"`
	Users    []userInfo `json:"users,omitempty"`
	Groups   []group    `json:"groups,omitempty"`
}

func newDirectory(data *os.Root, robin, morgan string) (*directory, error) {
	d := &directory{data: data, users: make(map[string]*account), revision: 1}
	for _, name := range []string{"robin", "morgan"} {
		home, err := d.createFolder(name, true)
		if err != nil {
			return nil, err
		}
		password := morgan
		if name == "robin" {
			password = robin
		}
		d.users[name] = newAccount(name, password, home)
	}
	d.users["robin"].admin = true
	shared, err := d.createFolder("Field team", false)
	if err != nil {
		return nil, err
	}
	d.groups = []group{{Folder: shared, Members: []string{"morgan", "robin"}}}
	return d, nil
}

const noteName = "Read me.txt"

func (d *directory) createFolder(name string, private bool) (folder, error) {
	f := folder{ID: rand.Text(), Name: name, Private: private}
	if err := d.data.Mkdir(f.ID, 0700); err != nil {
		return folder{}, err
	}
	note := "Field notes for " + name + ".\n"
	if private {
		note = "Private notes for " + name + ".\n"
	}
	if err := d.data.WriteFile(f.ID+"/"+noteName, []byte(note), 0600); err != nil {
		d.data.Remove(f.ID + "/" + noteName)
		d.data.Remove(f.ID)
		return folder{}, err
	}
	if d.store != nil {
		for _, path := range []string{f.ID + "/" + noteName, f.ID, "."} {
			file, err := d.data.Open(path)
			if err != nil {
				return folder{}, err
			}
			err = file.Sync()
			file.Close()
			if err != nil {
				return folder{}, err
			}
		}
	}
	return f, nil
}

func (d *directory) folders(a *account) []folder {
	out := []folder{a.home}
	for _, g := range d.groups {
		if slices.Contains(g.Members, a.name) {
			out = append(out, g.Folder)
		}
	}
	return out
}

func (d *directory) overview(a *account) overview {
	out := overview{User: a.name, Folders: d.folders(a)}
	if a.admin {
		out.Revision = d.revision
		out.Groups = slices.Clone(d.groups)
		for _, u := range d.users {
			out.Users = append(out.Users, userInfo{u.name, u.desktop, u.admin})
		}
		slices.SortFunc(out.Users, func(a, b userInfo) int { return strings.Compare(a.Name, b.Name) })
	}
	return out
}

var errHidden = errors.New("folder unavailable")

// Only the fixed, generated note in an authorized directory can be read.
// No guest path, arbitrary file name or identity is accepted from a client.
func (d *directory) read(a *account, id string) (string, error) {
	for _, f := range d.folders(a) {
		if f.ID != id {
			continue
		}
		if d.readSharedNote != nil {
			return d.readSharedNote(f.ID)
		}
		dir, err := d.data.Lstat(f.ID)
		if err != nil || !dir.IsDir() {
			return "", errHidden
		}
		path := f.ID + "/" + noteName
		file, err := d.data.Lstat(path)
		if err != nil || !file.Mode().IsRegular() {
			return "", errHidden
		}
		data, err := d.data.ReadFile(path)
		return string(data), err
	}
	return "", errHidden
}

var userName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
var groupName = regexp.MustCompile(`^[\pL\pN][\pL\pN _-]{0,47}$`)

// New users have only a private home. New groups start empty. Every change
// that gives or withdraws shared access goes through review and confirmation.
func validCredentials(name, password string) bool {
	return userName.MatchString(name) && len([]rune(password)) >= 15 && len(password) <= 512 && strings.TrimSpace(password) != ""
}

func (d *directory) createUser(name, password string) string {
	if !validCredentials(name, password) {
		return "INVALID_REQUEST"
	}
	if d.users[name] != nil {
		return "NAME_TAKEN"
	}
	home, err := d.createFolder(name, true)
	if err != nil {
		return "ACCESS_UNAVAILABLE"
	}
	d.users[name] = newAccount(name, password, home)
	d.revision++
	return ""
}

func (d *directory) createGroup(name string) string {
	if !groupName.MatchString(name) || strings.TrimSpace(name) != name {
		return "INVALID_REQUEST"
	}
	for _, g := range d.groups {
		if strings.EqualFold(name, g.Folder.Name) {
			return "NAME_TAKEN"
		}
	}
	f, err := d.createFolder(name, false)
	if err != nil {
		return "ACCESS_UNAVAILABLE"
	}
	d.groups = append(d.groups, group{Folder: f, Members: []string{}})
	d.revision++
	return ""
}

type change struct {
	Revision int      `json:"revision"`
	Action   string   `json:"action"`
	Group    string   `json:"group"`
	Members  []string `json:"members"`
	User     string   `json:"user"`
}

type confirmation struct {
	Token   string   `json:"token"`
	Action  string   `json:"action"`
	Folders []folder `json:"folders"`
	Gain    []string `json:"gain"`
	Lose    []string `json:"lose"`
	expires time.Time
	change  change
}

func (d *directory) review(c change, now time.Time) (*confirmation, string) {
	if c.Revision != d.revision {
		return nil, "REVIEW_EXPIRED"
	}
	result := &confirmation{Token: rand.Text(), Action: c.Action, expires: now.Add(2 * time.Minute), change: c, Gain: []string{}, Lose: []string{}}
	switch c.Action {
	case "membership":
		if c.Members == nil || c.User != "" {
			return nil, "INVALID_REQUEST"
		}
		slices.Sort(c.Members)
		for _, g := range d.groups {
			if g.Folder.ID != c.Group {
				continue
			}
			result.Folders = []folder{g.Folder}
			for i, name := range c.Members {
				if a := d.users[name]; a == nil || !a.desktop || i > 0 && name == c.Members[i-1] {
					return nil, "INVALID_REQUEST"
				}
				if !slices.Contains(g.Members, name) {
					result.Gain = append(result.Gain, name)
				}
			}
			for _, name := range g.Members {
				if !slices.Contains(c.Members, name) {
					result.Lose = append(result.Lose, name)
				}
			}
		}
	case "disable", "enable":
		a := d.users[c.User]
		if a == nil || a.admin || c.Group != "" || c.Members != nil || a.desktop != (c.Action == "disable") {
			return nil, "INVALID_REQUEST"
		}
		result.Folders = d.folders(a)
		if a.desktop {
			result.Lose = []string{a.name}
		} else {
			result.Gain = []string{a.name}
		}
	default:
		return nil, "INVALID_REQUEST"
	}
	if len(result.Gain)+len(result.Lose) == 0 {
		return nil, "INVALID_REQUEST"
	}
	return result, ""
}

// Apply only the stored operation. Membership slices are replaced, never
// edited in place, so an earlier response can be encoded outside the lock.
func (d *directory) apply(c change) {
	switch c.Action {
	case "membership":
		for i, g := range d.groups {
			if g.Folder.ID == c.Group {
				d.groups[i].Members = c.Members
			}
		}
	case "disable", "enable":
		d.users[c.User].desktop = c.Action == "enable"
		if c.Action == "disable" {
			for i, g := range d.groups {
				d.groups[i].Members = slices.DeleteFunc(slices.Clone(g.Members), func(name string) bool { return name == c.User })
			}
		}
	}
	d.revision++
}
