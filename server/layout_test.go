package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const sampleLayout = `{"version":1,"revision":0,"windows":[
	{"appId":"browser","number":2,"layer":1,"mode":"left","normal":{"left":20,"top":40,"width":740,"height":460},"context":{"version":1,"data":"guide"}},
	{"appId":"browser","number":3,"layer":0,"mode":"maximized","normal":{"left":120,"top":60,"width":630,"height":380}}
]}`

func (r *review) readLayout(auth ticket) desktopLayout {
	r.Helper()
	res := r.check(request("GET", layoutPath, auth, ""), 200)
	var result desktopLayout
	if json.Unmarshal(res.Body.Bytes(), &result) != nil || !result.valid() {
		r.Fatal("invalid layout response")
	}
	return result
}

func TestLayoutAcrossSessions(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	second := r.signIn()
	other := r.loginAs("morgan", "morgan-test-only")
	r.check(request("PUT", layoutPath, first, sampleLayout), 204)
	r.check(request("DELETE", api, first, ""), 204)
	r.check(request("GET", layoutPath, first, ""), 401)
	got := r.readLayout(second)
	if got.Revision != 1 || len(got.Windows) != 2 || got.Windows[0].Number != 2 ||
		got.Windows[0].Mode != "left" || got.Windows[1].Layer != 0 ||
		got.Windows[1].Normal.Width != 630 || string(got.Windows[0].Context.Data) != `"guide"` {
		t.Fatal("second device lost window state")
	}
	if layout := r.readLayout(other); len(layout.Windows) != 0 || layout.Revision != 0 {
		t.Fatal("another account inherited the layout")
	}
	switched := ticket{other.cookie, second.token}
	r.check(request("GET", layoutPath+"?user=robin", switched, ""), 403)
	r.check(request("PUT", layoutPath, switched, sampleLayout), 403)
	r.check(request("PUT", layoutPath, second, sampleLayout), 409)
	r.check(request("PUT", layoutPath, second, `{"version":1,"revision":1,"windows":[]}`), 204)
	if layout := r.readLayout(r.signIn()); len(layout.Windows) != 0 || layout.Revision != 2 {
		t.Fatal("closed windows reappeared")
	}
}

func TestWallpaperIsolation(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	other := r.loginAs("morgan", "morgan-test-only")
	body := `{"version":1,"revision":0,"windows":[],"preferences":{"wallpaper":"tide"}}`
	r.check(request("PUT", layoutPath, first, strings.Replace(body, "tide", "https://example.invalid", 1)), 400)
	r.check(request("PUT", layoutPath, first, body), 204)
	if p := r.readLayout(r.signIn()).Preferences; p == nil || p.Wallpaper != "tide" {
		t.Fatal("lost wallpaper on a second sign-in")
	}
	if r.readLayout(other).Preferences != nil {
		t.Fatal("another user inherited the wallpaper")
	}
	r.check(request("PUT", layoutPath, first, body), 409)
}

func TestLayoutTheme(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	other := r.loginAs("morgan", "morgan-test-only")
	body := `{"version":1,"revision":0,"windows":[],"preferences":{"theme":"dark","wallpaper":"iris"}}`
	for _, invalid := range []string{`"system"`, `"Dark"`, `true`, `42`} {
		r.check(request("PUT", layoutPath, first, strings.Replace(body, `"dark"`, invalid, 1)), 400)
	}
	r.check(request("PUT", layoutPath, first, body), 204)
	if r.readLayout(other).Preferences != nil {
		t.Fatal("new account inherited another user's theme")
	}
	r.check(request("PUT", layoutPath, other, strings.Replace(body, "dark", "light", 1)), 204)
	if p := r.readLayout(r.signIn()).Preferences; p == nil || p.Theme != "dark" || p.Wallpaper != "iris" {
		t.Fatal("theme or wallpaper changed across sessions")
	}
	if p := r.readLayout(other).Preferences; p == nil || p.Theme != "light" {
		t.Fatal("lost the second user's theme")
	}
}

func TestLayoutPins(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	other := r.loginAs("morgan", "morgan-test-only")
	body := `{"version":1,"revision":0,"windows":[],"preferences":{"wallpaper":"iris","pins":["notes","file-manager"]}}`
	for _, invalid := range []string{`"notes"`, `[""]`, `["../notes"]`, `["Notes"]`, `["notes","notes"]`, `[123]`, `["` + strings.Repeat("x", 65) + `"]`} {
		r.check(request("PUT", layoutPath, first, strings.Replace(body, `["notes","file-manager"]`, invalid, 1)), 400)
	}
	r.check(request("PUT", layoutPath, first, body), 204)
	second := r.signIn()
	if p := r.readLayout(second).Preferences; p == nil || p.Wallpaper != "iris" || !slices.Equal(p.Pins, []string{"notes", "file-manager"}) {
		t.Fatal("lost taskbar order or wallpaper on a second sign-in")
	}
	if r.readLayout(other).Preferences != nil {
		t.Fatal("another user inherited the taskbar")
	}
	r.check(request("PUT", layoutPath, second, `{"version":1,"revision":1,"windows":[],"preferences":{"pins":[]}}`), 204)
	r.check(request("PUT", layoutPath, first, body), 409)
	if p := r.readLayout(first).Preferences; p == nil || p.Pins == nil || len(p.Pins) != 0 {
		t.Fatal("empty taskbar reverted to defaults")
	}
}

func TestLayoutAuthorization(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	r.check(request("GET", layoutPath, ticket{}, ""), 401)
	r.check(request("PUT", layoutPath, ticket{cookie: auth.cookie}, sampleLayout), 403)
	foreign := request("PUT", layoutPath, auth, sampleLayout)
	foreign.Header.Set("Origin", "https://example.invalid")
	r.check(foreign, 403)
	user := r.app.directory.users["robin"]
	user.desktop = false
	r.check(request("GET", layoutPath, auth, ""), 403)
	r.check(request("PUT", layoutPath, auth, sampleLayout), 403)
	user.desktop = true
	r.now = r.now.Add(idleTTL - time.Second)
	r.check(request("PUT", layoutPath, auth, sampleLayout), 204)
	r.readLayout(auth)
	r.now = r.now.Add(time.Second)
	r.check(request("GET", layoutPath, auth, ""), 401)
	r.check(request("PUT", layoutPath, auth, sampleLayout), 401)
}

func TestLayoutValidation(t *testing.T) {
	r := setup(t)
	auth := r.signIn()
	for _, change := range [][2]string{
		{`"version":1`, `"version":2`},
		{`"revision":0`, `"revision":0,"user":"morgan"`},
		{`"number":3`, `"number":2`},
		{`"layer":0`, `"layer":1`},
		{`"left"`, `"hidden"`},
		{`"width":740`, `"width":-10`},
		{`"browser"`, `"../example"`},
		{`"guide"`, `"` + strings.Repeat("x", 4097) + `"`},
		{`"guide"`, `"` + strings.Repeat("x", 65536) + `"`},
	} {
		r.check(request("PUT", layoutPath, auth, strings.Replace(sampleLayout, change[0], change[1], 1)), 400)
	}
	if layout := r.readLayout(auth); len(layout.Windows) > 0 || layout.Revision != 0 {
		t.Fatal("invalid data replaced the layout")
	}
}

func TestLayoutShortcuts(t *testing.T) {
	r := setup(t)
	first := r.signIn()
	other := r.loginAs("morgan", "morgan-test-only")
	body := `{"version":1,"revision":0,"windows":[],"preferences":{"wallpaper":"iris","shortcuts":[{"appId":"file-manager","left":0,"top":270}]}}`
	for _, change := range [][2]string{
		{`"file-manager"`, `"../example"`},
		{`"left":0`, `"left":-1`},
		{`"left":0`, `"left":0.5`},
		{`"left":0,`, ""},
		{`"top":270`, `"top":null`},
		{`"top":270`, `"top":1000001`},
		{`"top":270`, `"top":270,"extra":"x"`},
		{`"top":270}`, `"top":270},{"appId":"file-manager","left":6,"top":12}`},
	} {
		r.check(request("PUT", layoutPath, first, strings.Replace(body, change[0], change[1], 1)), 400)
	}
	var positions []string
	for i := 0; i <= 100; i++ {
		positions = append(positions, `{"appId":"app-`+strconv.Itoa(i)+`","left":0,"top":0}`)
	}
	tooMany := `{"version":1,"revision":0,"windows":[],"preferences":{"shortcuts":[` + strings.Join(positions, ",") + `]}}`
	r.check(request("PUT", layoutPath, first, tooMany), 400)
	r.check(request("PUT", layoutPath, first, body), 204)
	p := r.readLayout(r.signIn()).Preferences
	if p == nil || p.Wallpaper != "iris" || len(p.Shortcuts) != 1 || p.Shortcuts[0].AppID != "file-manager" ||
		*p.Shortcuts[0].Left != 0 || *p.Shortcuts[0].Top != 270 {
		t.Fatal("lost shortcut or wallpaper on a second sign-in")
	}
	if r.readLayout(other).Preferences != nil {
		t.Fatal("another user inherited the shortcuts")
	}
	r.check(request("PUT", layoutPath, first, body), 409)
	r.check(request("PUT", layoutPath, first, `{"version":1,"revision":1,"windows":[],"preferences":{"wallpaper":"iris","shortcuts":[]}}`), 204)
	if p := r.readLayout(first).Preferences; p == nil || p.Wallpaper != "iris" || len(p.Shortcuts) != 0 {
		t.Fatal("reset should only clear shortcuts")
	}
}
