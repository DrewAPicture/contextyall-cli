//go:build unix

package config

import (
	"os"
	"syscall"
)

// ownedByMe reports whether p belongs to the current user (or root) and
// isn't writable by everyone, so another account on this machine can't
// have planted or changed it.
func ownedByMe(p string) bool {
	st, err := os.Lstat(p)
	if err != nil {
		return false
	}
	if st.Mode().Perm()&0o002 != 0 && !st.IsDir() {
		return false
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	return int(sys.Uid) == os.Geteuid() || sys.Uid == 0
}
