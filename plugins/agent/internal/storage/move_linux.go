package storage

import "golang.org/x/sys/unix"

func move(fd int, a, b string, swap bool) error {
	flags := uint(unix.RENAME_NOREPLACE)
	if swap {
		flags = unix.RENAME_EXCHANGE
	}
	return unix.Renameat2(fd, a, fd, b, flags)
}
