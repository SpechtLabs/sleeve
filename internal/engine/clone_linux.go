package engine

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// cloneFile shares the blocks on Btrfs, so a copy needs no time and no space.
func cloneFile(from, to string) error {
	in, err := os.Open(from) //nolint:gosec // a file of the drop
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // our own work folder
	if err != nil {
		return err
	}
	return errors.Join(unix.IoctlFileClone(int(out.Fd()), int(in.Fd())), out.Close()) //nolint:gosec // file descriptors are small
}
