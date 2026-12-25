package backup

import "golang.org/x/sys/unix"

func exchange(from, to int, name string, replace bool) error {
	flag := uint(unix.RENAME_NOREPLACE)
	if replace {
		flag = unix.RENAME_EXCHANGE
	}
	return unix.Renameat2(from, name, to, name, flag)
}
