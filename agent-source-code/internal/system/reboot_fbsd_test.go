package system

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestCheckFreeBSDRebootRequired(t *testing.T) {
	tests := []struct {
		name       string
		jailed     string
		installed  string
		running    string
		failK      bool
		want       bool
		wantReason string
	}{
		{name: "same kernel", jailed: "0", installed: "14.1-RELEASE-p5", running: "14.1-RELEASE-p5"},
		{name: "patched kernel installed", jailed: "0", installed: "14.1-RELEASE-p6", running: "14.1-RELEASE-p5", want: true, wantReason: "Running kernel: 14.1-RELEASE-p5, Installed kernel: 14.1-RELEASE-p6"},
		{name: "upgraded release installed", jailed: "0", installed: "14.2-RELEASE", running: "14.1-RELEASE-p6", want: true, wantReason: "Installed kernel: 14.2-RELEASE"},
		{name: "jail is skipped", jailed: "1", installed: "14.2-RELEASE", running: "14.1-RELEASE"},
		{name: "freebsd-version fails", jailed: "0", failK: true, running: "14.1-RELEASE"},
		{name: "jail status unknown is skipped", jailed: "", installed: "14.2-RELEASE", running: "14.1-RELEASE"},
		{name: "older kernel installed than running", jailed: "0", installed: "14.1-RELEASE-p5", running: "14.1-RELEASE-p6"},
		{name: "rc to release", jailed: "0", installed: "14.2-RELEASE", running: "14.2-RC1", want: true},
		{name: "unparseable versions", jailed: "0", installed: "weird", running: "14.1-RELEASE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := freebsdCommand
			t.Cleanup(func() { freebsdCommand = orig })
			freebsdCommand = func(name string, args ...string) (string, error) {
				switch strings.Join(append([]string{name}, args...), " ") {
				case "sysctl -n security.jail.jailed":
					return tc.jailed, nil
				case "freebsd-version -k":
					if tc.failK {
						return "", errors.New("not found")
					}
					return tc.installed, nil
				case "freebsd-version -r":
					return tc.running, nil
				}
				t.Fatalf("unexpected command %s %v", name, args)
				return "", nil
			}
			logger := logrus.New()
			logger.SetOutput(io.Discard)
			got, reason := New(logger).checkFreeBSDRebootRequired()
			if got != tc.want {
				t.Fatalf("got %v, want %v (reason %q)", got, tc.want, reason)
			}
			if tc.wantReason != "" && !strings.Contains(reason, tc.wantReason) {
				t.Fatalf("reason %q does not contain %q", reason, tc.wantReason)
			}
		})
	}
}

func TestCompareFreeBSDVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"14.1-RELEASE-p6", "14.1-RELEASE-p5", 1},
		{"14.1-RELEASE", "14.1-RELEASE-p1", -1},
		{"14.2-RC2", "14.2-RC1", 1},
		{"14.2-BETA3", "14.2-RC1", -1},
		{"15.0-CURRENT", "15.0-CURRENT", 0},
		{"13.4-STABLE", "14.0-RELEASE", -1},
	}
	for _, c := range cases {
		got, ok := compareFreeBSDVersions(c.a, c.b)
		if !ok || got != c.want {
			t.Errorf("compare(%q,%q) = %d,%v want %d", c.a, c.b, got, ok, c.want)
		}
	}
}
