package update

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed install.sh
var installer string

// Only replace an installation created by Waraq's per-user installer.
func Managed(current string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	return managed(home, exe, current)
}

func installedBinary(home string) string {
	return filepath.Join(home, ".local", "lib", "waraq", "bin", "waraq")
}

func managed(home, exe, current string) bool {
	bin := installedBinary(home)
	if exe != bin || numbers(current) == nil {
		return false
	}
	link, err := os.Readlink(filepath.Join(home, ".local", "bin", "waraq"))
	if err != nil || link != bin {
		return false
	}
	v, err := os.ReadFile(filepath.Join(home, ".local", "lib", "waraq", ".version"))
	return err == nil && strings.TrimSpace(string(v)) == current
}

// Restart replaces the process after Qt and the library have shut down.
// The old executable was moved away during installation, so resolve the new
// binary from the same managed location the installer uses.
func Restart(installed string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	bin := installedBinary(home)
	if !managed(home, bin, installed) {
		return errors.New("installation changed before restart")
	}
	return syscall.Exec(bin, []string{bin}, os.Environ())
}

// Install runs only the installer shipped in this executable. Pass the pinned
// asset details as arguments. The installer rechecks ownership under its lock.
func (r Release) Install(current string) error {
	if !r.NewerThan(current) || len(r.Digest) != 64 || !Managed(current) {
		return errors.New("not an eligible update")
	}
	return exec.Command("/bin/sh", "-c", installer, "waraq-update", "--update", r.Version, r.Digest, current).Run()
}

// Reserve the next daily check before making a request, including on failure.
// A manual check bypasses the interval. Never require a writable cache for it.
func ShouldCheck(manual bool, now time.Time) bool {
	root, err := os.UserCacheDir()
	if err != nil {
		return manual
	}
	dir := filepath.Join(root, "waraq")
	path := filepath.Join(dir, "update-check")
	if !manual {
		if info, err := os.Stat(path); err == nil {
			if age := now.Sub(info.ModTime()); age >= 0 && age < 24*time.Hour {
				return false
			}
		}
	}
	if os.MkdirAll(dir, 0700) != nil {
		return manual
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return manual
	}
	return file.Close() == nil || manual
}
