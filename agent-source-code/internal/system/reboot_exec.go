package system

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

const rebootMessage = "PatchMon: rebooting to finish installing updates"

// rebootCommand returns the command that reboots the host after delay.
// shutdown(8) on Linux and the BSDs counts in whole minutes, so the delay is rounded up there.
func rebootCommand(goos string, alpine bool, delay time.Duration) (string, []string) {
	if delay < 0 {
		delay = 0
	}
	seconds := int((delay + time.Second - 1) / time.Second)
	switch {
	case goos == "windows":
		shutdown := "shutdown.exe"
		if root := os.Getenv("SystemRoot"); root != "" {
			shutdown = filepath.Join(root, "System32", "shutdown.exe")
		}
		return shutdown, []string{"/r", "/t", strconv.Itoa(seconds), "/c", rebootMessage, "/d", "p:2:17"}
	case alpine:
		// BusyBox reboot takes its delay in seconds and has no wall message.
		return "reboot", []string{"-d", strconv.Itoa(seconds)}
	default:
		minutes := (seconds + 59) / 60
		when := "now"
		if minutes > 0 {
			when = "+" + strconv.Itoa(minutes)
		}
		return "shutdown", []string{"-r", when, rebootMessage}
	}
}

// ScheduleReboot asks the OS to reboot the host after delay and returns once the request is accepted.
func ScheduleReboot(delay time.Duration) error {
	name, args := rebootCommand(runtime.GOOS, runtime.GOOS == "linux" && isAlpine(), delay)
	cmd := exec.Command(name, args...)
	if name == "reboot" {
		// BusyBox reboot -d sleeps for the delay before rebooting, so let it run in the background.
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start %s: %w", name, err)
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, string(out))
	}
	return nil
}
