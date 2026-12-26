package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/Florian-Cullmann/runmybox/server/vm"
)

func TestCheckNeverEnablesManagement(t *testing.T) {
	for _, tt := range []struct {
		code string
		exit int
	}{
		{vm.APIAvailable, 0},
		{"KVM_ACCESS_DENIED", 1},
		{"KVM_UNAVAILABLE", 1},
		{"", 1},
	} {
		t.Run(tt.code, func(t *testing.T) {
			var out, diag bytes.Buffer
			exit := run([]string{"check"}, &out, &diag, func() vm.Capability {
				return vm.Capability{Code: tt.code}
			})
			var result report
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if exit != tt.exit || diag.Len() != 0 || result.Platform == "" || result.KVM.Code != tt.code ||
				result.ManagementEnabled || !strings.Contains(out.String(), `"managementEnabled":false`) {
				t.Fatalf("exit %d, report %q, diagnostic %q", exit, out.String(), diag.String())
			}
		})
	}
}

func TestRejectControlAndOverridesBeforeProbe(t *testing.T) {
	for _, tt := range []struct {
		args []string
		exit int
	}{
		{[]string{"create", "--admin", "private"}, 1},
		{[]string{"inspect", "private"}, 1},
		{[]string{"start"}, 1},
		{[]string{"stop", "private"}, 1},
		{nil, 2},
		{[]string{"unknown"}, 2},
		{[]string{"check", "--device", "private"}, 2},
		{[]string{"check", "--emulate"}, 2},
		{[]string{"check", "start"}, 2},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var out, diag bytes.Buffer
			exit := run(tt.args, &out, &diag, func() vm.Capability {
				t.Fatal("unexpected host probe")
				return vm.Capability{}
			})
			if exit != tt.exit || out.Len() != 0 || diag.Len() == 0 || strings.Contains(diag.String(), "private") {
				t.Fatalf("exit %d, output %q, diagnostic %q", exit, out.String(), diag.String())
			}
			if tt.exit == 1 && diag.String() != disabled+"\n" {
				t.Errorf("missing management denial for %q", tt.args[0])
			}
		})
	}
}

func TestFailedOutputCannotReportSuccess(t *testing.T) {
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	var diag bytes.Buffer
	if run([]string{"check"}, writer, &diag, func() vm.Capability {
		return vm.Capability{Code: vm.APIAvailable, APIVersion: 12}
	}) != 1 || diag.Len() == 0 {
		t.Fatal("failed report did not signal an error")
	}
}
