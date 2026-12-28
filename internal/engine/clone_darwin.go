package engine

import (
	"os"

	"golang.org/x/sys/unix"
)

func cloneFile(from, to string) error {
	if err := os.Remove(to); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := unix.Clonefile(from, to, unix.CLONE_NOFOLLOW); err != nil {
		return err
	}
	return os.Chmod(to, 0o600)
}
