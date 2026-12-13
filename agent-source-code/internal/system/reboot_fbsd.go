package system

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// freebsdCommand runs a FreeBSD tool and returns its trimmed output; tests replace it.
var freebsdCommand = func(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

// checkFreeBSDRebootRequired reports a reboot when the installed kernel is newer than the running one.
// freebsd-update installs a new kernel into /boot/kernel but the old one keeps running until a reboot;
// freebsd-version -k reads the installed kernel and -r the running one.
// A custom kernel rebuilt without a new version string is not detected.
func (d *Detector) checkFreeBSDRebootRequired() (bool, string) {
	// A jail shares the host's running kernel, so its own /boot says nothing about it.
	// When jail status is unknown, stay quiet rather than risk an automatic reboot.
	jailed, err := freebsdCommand("sysctl", "-n", "security.jail.jailed")
	if err != nil || jailed != "0" {
		d.logger.WithError(err).Debug("FreeBSD: jailed or jail status unknown, skipping kernel reboot check")
		return false, ""
	}
	installed, err := freebsdCommand("freebsd-version", "-k")
	if err != nil || installed == "" {
		d.logger.WithError(err).Debug("freebsd-version -k failed")
		return false, ""
	}
	running, err := freebsdCommand("freebsd-version", "-r")
	if err != nil || running == "" {
		d.logger.WithError(err).Debug("freebsd-version -r failed")
		return false, ""
	}
	cmp, ok := compareFreeBSDVersions(installed, running)
	if !ok || cmp <= 0 {
		d.logger.Debug("FreeBSD: no reboot required")
		return false, ""
	}
	return true, "Kernel version mismatch | Running kernel: " + running + ", Installed kernel: " + installed
}

// 14.1-RELEASE-p5, 15.0-CURRENT, 14.2-RC1, 13.4-STABLE
var freebsdVersionRe = regexp.MustCompile(`^(\d+)\.(\d+)-([A-Z]+)(\d*)(?:-p(\d+))?`)

var freebsdBranchRank = map[string]int{"ALPHA": 1, "BETA": 2, "PRERELEASE": 3, "RC": 3, "RELEASE": 4}

// compareFreeBSDVersions orders two freebsd-version strings; ok is false when either cannot be parsed.
func compareFreeBSDVersions(a, b string) (int, bool) {
	pa, okA := parseFreeBSDVersion(a)
	pb, okB := parseFreeBSDVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

// parseFreeBSDVersion returns major, minor, branch rank, branch number and patch level.
func parseFreeBSDVersion(v string) ([5]int, bool) {
	m := freebsdVersionRe.FindStringSubmatch(v)
	if m == nil {
		return [5]int{}, false
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	return [5]int{num(m[1]), num(m[2]), freebsdBranchRank[m[3]], num(m[4]), num(m[5])}, true
}
