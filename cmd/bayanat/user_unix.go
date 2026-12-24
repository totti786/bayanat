//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// private keeps new files to the user running the app: the database and its
// backups hold password hashes and signing keys.
func private() { syscall.Umask(0o077) }

// stepDown gives the data to an unprivileged user and becomes that user. The
// container starts as root only because volumes made by the original app belong
// to root.
func stepDown(as, dir string) error {
	if os.Getuid() != 0 {
		return nil
	}
	var uid, gid int
	if _, err := fmt.Sscanf(as, "%d:%d", &uid, &gid); err != nil || uid <= 0 || gid <= 0 {
		return fmt.Errorf("RUN_AS must look like 65532:65532, not %q", as)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if s, ok := i.Sys().(*syscall.Stat_t); ok && int(s.Uid) == uid && int(s.Gid) == gid {
			return nil
		}
		return os.Lchown(p, uid, gid)
	})
	if err != nil {
		return fmt.Errorf("give %s to user %d: %w", dir, uid, err)
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}
