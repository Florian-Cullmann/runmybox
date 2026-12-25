package backup

import "golang.org/x/sys/unix"

func exchange(from, to int, name string, replace bool) error {
	flag := uint32(unix.RENAME_EXCL)
	if replace {
		flag = unix.RENAME_SWAP
	}
	return unix.RenameatxNp(from, name, to, name, flag)
}
