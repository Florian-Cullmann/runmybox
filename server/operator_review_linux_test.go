package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/processviewer"
	"github.com/Florian-Cullmann/runmybox/server/terminal"
)

// The private socket, console grants and launch path are absent from server builds.
type operatorWorker struct {
	net.Conn
	in *bufio.Reader
}

type operatorReply struct {
	OK     bool
	Key    int
	Rows   []processviewer.Row
	Output string
}

// All calls run under the session lock, except startup checks before serving.
// No user name, request header or credential crosses this boundary.
func (worker operatorWorker) call(op string, key int, action string) operatorReply {
	var result operatorReply
	if worker.SetDeadline(time.Now().Add(2*time.Second)) == nil &&
		json.NewEncoder(worker.Conn).Encode(map[string]any{"op": op, "key": key, "action": action}) == nil {
		line, err := worker.in.ReadSlice('\n')
		if err == nil && json.Unmarshal(line, &result) == nil {
			return result
		}
	}
	worker.Close()
	return operatorReply{}
}

func (worker operatorWorker) adapters() operatorTools {
	return operatorTools{
		processes: func() ([]processviewer.Row, error) {
			res := worker.call("processes", 0, "")
			if !res.OK {
				return nil, errors.New("process source unavailable")
			}
			return res.Rows, nil
		},
		terminal: func() *terminal.Connection {
			res := worker.call("open", 0, "")
			if !res.OK || res.Key <= 0 {
				return nil
			}
			return &terminal.Connection{
				Alive: func() bool { return worker.call("check", res.Key, "").OK },
				Run: func(action string) (string, bool) {
					reply := worker.call("run", res.Key, action)
					return reply.Output, reply.OK
				},
				Stop: func() {
					if !worker.call("close", res.Key, "").OK {
						worker.Close()
					}
				},
			}
		},
	}
}

func checkOperatorWorker(t *testing.T, worker operatorWorker) {
	r := setup(t)
	r.app.tools = worker.adapters()
	admin := r.signIn()
	member := r.loginAs("morgan", "morgan-test-only")
	checkChildren := func(count int) {
		t.Helper()
		rows, ok := r.app.tools.processes.Snapshot()
		if !ok || len(rows) != 1+count || rows[0].PID != 1 {
			t.Fatal("wrong number of isolated processes")
		}
	}
	checkChildren(0)
	r.check(request("GET", processesPath, admin, ""), 403)
	r.check(request("POST", terminalPath, admin, ""), 403)
	if r.app.operatorPermission("grant morgan terminal") || !r.app.operatorPermission("grant robin processes") {
		t.Fatal("invalid grant result")
	}
	r.check(request("GET", processesPath, admin, ""), 200)
	r.check(request("POST", terminalPath, admin, ""), 403)
	if !r.app.operatorPermission("grant robin terminal") {
		t.Fatal("missing terminal grant")
	}
	r.check(request("POST", terminalPath, member, ""), 403)
	ref := r.openTerminal(admin)
	checkChildren(1)
	for _, item := range [][2]string{{"identity", "15102"}, {"location", "/"}, {"samples", ""}, {"location", "/samples"}, {"list", "note.txt"}, {"note", "Generated sample only."}, {"root", ""}, {"location", "/"}} {
		res := r.check(operatorRequest(admin, ref, item[0]), 200)
		var reply struct{ Output string }
		if json.Unmarshal(res.Body.Bytes(), &reply) != nil || reply.Output != item[1] {
			t.Fatal("unexpected diagnostic result")
		}
	}
	r.check(operatorRequest(admin, ref, "invalid"), 400)
	r.check(request("POST", lockPath, admin, ""), 204)
	checkChildren(0)
	r.check(operatorRequest(admin, ref, "location"), 401)
	admin = r.signIn()
	ref = r.openTerminal(admin)
	if !r.app.operatorPermission("revoke robin terminal") {
		t.Fatal("failed to withdraw access")
	}
	checkChildren(0)
	r.check(operatorRequest(admin, ref, "location"), 403)
	r.check(request("POST", terminalPath, admin, ""), 403)
	r.check(request("GET", processesPath, admin, ""), 200)
	if !r.app.operatorPermission("grant robin terminal") {
		t.Fatal("missing second grant")
	}
	r.check(operatorRequest(admin, ref, "location"), 403)
	r.openTerminal(admin)
	r.check(request("DELETE", api, admin, ""), 204)
	checkChildren(0)
	fmt.Println("Isolated process list, shell state and denial checks passed. No shells after lock, withdrawal or logout.")
}

// TestOperatorDesktop runs solely in the disposable Debian guest. The initial
// check uses the real worker and local handlers before binding any listener.
func TestOperatorDesktop(t *testing.T) {
	mode := os.Getenv("RUNMYBOX_OPERATOR_MODE")
	if mode == "" {
		t.Skip("requires the isolated operator launcher")
	}
	host, err := os.Hostname()
	fd, parseErr := strconv.Atoi(os.Getenv("RUNMYBOX_OPERATOR_FD"))
	if err != nil || host != "lima-review" || os.Getuid() != 15100 || os.Geteuid() != 15100 || parseErr != nil || fd < 3 ||
		(mode != "check" && mode != "desktop") {
		t.Fatal("unexpected operator review environment")
	}
	file := os.NewFile(uintptr(fd), "isolated worker")
	if file == nil {
		t.Fatal("missing worker descriptor")
	}
	conn, err := net.FileConn(file)
	file.Close()
	if err != nil || conn.RemoteAddr().Network() != "unix" {
		t.Fatal("invalid worker descriptor")
	}
	defer conn.Close()
	worker := operatorWorker{conn, bufio.NewReaderSize(conn, 2048)}
	checkOperatorWorker(t, worker)
	if mode == "check" {
		return
	}

	data, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	site, err := os.OpenRoot("/opt/operator-review/ui/dist")
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	robin, morgan, casey := rand.Text(), rand.Text(), rand.Text()
	app, err := newService(site.FS(), localOrigin, data, robin, morgan)
	if err != nil || app.directory.createUser("casey", casey) != "" {
		t.Fatal("operator fixture unavailable")
	}
	app.directory.users["casey"].admin = true
	app.tools = worker.adapters()
	cert, err := tls.LoadX509KeyPair("cert.pem", "key.pem")
	if err != nil {
		t.Fatal("missing guest certificate")
	}
	server := httpServer(app)
	server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	listener, err := net.Listen("tcp4", server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	stopped := make(chan error, 1)
	go func() { stopped <- server.ServeTLS(listener, "", "") }()
	fmt.Printf("Open %s in Safari. SHA-256 fingerprint: %X\n", localOrigin, sha256.Sum256(cert.Certificate[0]))
	fmt.Printf("Administrator robin: %s\nAdministrator casey: %s\nMember morgan: %s\n", robin, casey, morgan)
	fmt.Println("No grants. Enter grant or revoke, name and processes or terminal. Use status to count shells. Enter to stop.")
	commands := make(chan string)
	go func() {
		defer close(commands)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			commands <- scanner.Text()
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			app.reapTerminals()
		case err := <-stopped:
			t.Fatal(err)
		case line := <-commands:
			switch {
			case line == "":
				return
			case line == "status":
				app.sessions.mu.Lock()
				rows, ok := app.tools.processes.Snapshot()
				app.sessions.mu.Unlock()
				if !ok || len(rows) == 0 {
					t.Fatal("worker unavailable")
				}
				fmt.Printf("Active shells: %d\n", len(rows)-1)
			case app.operatorPermission(line):
				fmt.Println("Updated", strings.Fields(line)[1], strings.Fields(line)[2])
			default:
				fmt.Println("Denied.")
			}
		}
	}
}
