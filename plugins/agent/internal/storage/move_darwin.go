package storage

import "golang.org/x/sys/unix"

func move(fd int, a, b string, swap bool) error {
	flags := uint32(unix.RENAME_EXCL)
	if swap {
		flags = unix.RENAME_SWAP
	}
	return unix.RenameatxNp(fd, a, fd, b, flags)
}
