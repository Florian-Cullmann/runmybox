package main

import (
	"strings"
	"testing"
)

func TestClockLayout(t *testing.T) {
	r := setup(t)
	robin := r.signIn()
	morgan := r.loginAs("morgan", "morgan-test-only")
	body := `{"version":1,"revision":0,"windows":[],"preferences":{"clock":{"left":330,"top":52}}}`
	for _, value := range []string{"-2", "0.1", "1000001"} {
		r.check(request("PUT", layoutPath, robin, strings.Replace(body, "330", value, 1)), 400)
	}
	r.check(request("PUT", layoutPath, robin, body), 204)
	if p := r.readLayout(r.signIn()).Preferences; p == nil || p.Clock == nil || p.Clock.Left != 330 || p.Clock.Top != 52 {
		t.Fatal("clock placement lost")
	}
	if r.readLayout(morgan).Preferences != nil {
		t.Fatal("clock shared between accounts")
	}
	r.check(request("PUT", layoutPath, robin, `{"version":1,"revision":1,"windows":[],"preferences":{}}`), 204)
	if p := r.readLayout(robin).Preferences; p != nil && p.Clock != nil {
		t.Fatal("removed clock reappeared")
	}
}
