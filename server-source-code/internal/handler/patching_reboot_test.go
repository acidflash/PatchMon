package handler

import (
	"strings"
	"testing"
)

func TestAgentSupportsReboot(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		version *string
		want    bool
	}{
		{nil, false},
		{str(""), false},
		{str("2.1.9"), false},
		{str("2.1.10-rc.1"), true},
		{str("2.1.10"), true},
		{str("2.2.0"), true},
	}
	for _, tc := range cases {
		if got := agentSupportsReboot(tc.version); got != tc.want {
			v := "<nil>"
			if tc.version != nil {
				v = *tc.version
			}
			t.Errorf("agentSupportsReboot(%q) = %v, want %v", v, got, tc.want)
		}
	}
}

func TestRebootNotificationMessage(t *testing.T) {
	if m := rebootNotificationMessage("web", false, false); strings.Contains(m, "automatic") {
		t.Errorf("manual run mentions automatic reboot: %q", m)
	}
	if m := rebootNotificationMessage("web", true, true); !strings.Contains(m, "automatic reboot was requested") {
		t.Errorf("sent auto reboot not reported: %q", m)
	}
	if m := rebootNotificationMessage("web", true, false); !strings.Contains(m, "manually") {
		t.Errorf("failed auto reboot not reported: %q", m)
	}
}
