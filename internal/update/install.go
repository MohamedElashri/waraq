package update

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func managed(home, exe, current string) bool {
	dir := filepath.Join(home, ".local", "lib", "waraq")
	bin := filepath.Join(dir, "bin", "waraq")
	if exe != bin || numbers(current) == nil {
		return false
	}
	link, err := os.Readlink(filepath.Join(home, ".local", "bin", "waraq"))
	if err != nil || link != bin {
		return false
	}
	v, err := os.ReadFile(filepath.Join(dir, ".version"))
	return err == nil && strings.TrimSpace(string(v)) == current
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
