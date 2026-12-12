package system

import (
	"strings"
	"testing"
	"time"
)

func TestRebootCommand(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		alpine   bool
		delay    time.Duration
		wantName string
		wantArgs []string
	}{
		{"linux one minute", "linux", false, time.Minute, "shutdown", []string{"-r", "+1", rebootMessage}},
		{"linux rounds up", "linux", false, 61 * time.Second, "shutdown", []string{"-r", "+2", rebootMessage}},
		{"linux now", "linux", false, 0, "shutdown", []string{"-r", "now", rebootMessage}},
		{"freebsd", "freebsd", false, time.Minute, "shutdown", []string{"-r", "+1", rebootMessage}},
		{"alpine", "linux", true, time.Minute, "reboot", []string{"-d", "60"}},
		{"negative delay", "linux", true, -time.Second, "reboot", []string{"-d", "0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, args := rebootCommand(tt.goos, tt.alpine, tt.delay)
			if name != tt.wantName || strings.Join(args, "|") != strings.Join(tt.wantArgs, "|") {
				t.Fatalf("got %s %q, want %s %q", name, args, tt.wantName, tt.wantArgs)
			}
		})
	}
}

func TestRebootCommandWindows(t *testing.T) {
	t.Setenv("SystemRoot", `C:\Windows`)
	name, args := rebootCommand("windows", false, time.Minute)
	if !strings.HasSuffix(name, "shutdown.exe") {
		t.Fatalf("name = %q, want shutdown.exe", name)
	}
	want := []string{"/r", "/t", "60", "/c", rebootMessage, "/d", "p:2:17"}
	if strings.Join(args, "|") != strings.Join(want, "|") {
		t.Fatalf("args = %q, want %q", args, want)
	}
}
