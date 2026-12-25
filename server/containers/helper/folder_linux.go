package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// The sole managed fixture is immutable to the helper, desktop and apps.
// Check the entire subtree and reject links, extra entries or submounts.
func safeFolder() bool {
	entries, err := os.ReadDir(source)
	if err != nil || len(entries) != 1 || entries[0].Name() != "note.txt" {
		return false
	}
	for path, mode := range map[string]uint32{source: unix.S_IFDIR | 0555, source + "/note.txt": unix.S_IFREG | 0444} {
		fd, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		err = unix.Fstat(fd, &stat)
		unix.Close(fd)
		if err != nil || stat.Uid != 0 || stat.Mode != mode || (path != source && stat.Nlink != 1) {
			return false
		}
	}
	return true
}
