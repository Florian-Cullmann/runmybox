//go:build deployment_review

package main

import (
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// The emulated machine has only loopback. PID 1 checks serials, assembles the
// three generated members and mounts FUSE before dropping privileges. Nothing
// supplied by a client can select a disk, account mapping or descriptor.
func init() {
	systemProjection = deploymentShares
}

func deploymentShares(app *service) (func(), error) {
	d := app.directory
	if len(d.groups) != 1 || d.groups[0].Folder.Name != "Studio" ||
		len(d.users) != 2 || d.users["reviewer"] == nil || !d.users["reviewer"].admin ||
		d.users["member"] == nil || d.users["member"].admin {
		return nil, syscall.EACCES
	}
	var mount, device unix.Stat_t
	if unix.Fstat(4, &mount) != nil || unix.Lstat("/dev/fuse", &device) != nil ||
		mount.Mode&unix.S_IFMT != unix.S_IFCHR || device.Mode&unix.S_IFMT != unix.S_IFCHR ||
		mount.Rdev != device.Rdev {
		return nil, syscall.ENODEV
	}
	pair, err := os.ReadFile(primaryPath + "/registered")
	if err != nil {
		return nil, err
	}
	primary, secondary, ok := strings.Cut(string(pair), " ")
	if !ok || len(primary) != 36 || len(secondary) != 36 {
		return nil, syscall.ENODEV
	}
	reg := &lanRegistration{Primary: primary, Secondary: secondary,
		Users: []string{"reviewer", "member"}, Group: d.groups[0].Folder.ID}
	if err := reg.pin(); err != nil {
		return nil, err
	}
	root, err := d.data.Open(".")
	if err != nil {
		return nil, err
	}
	pool, err := os.Open(secondaryPath + "/private")
	if err != nil {
		root.Close()
		return nil, err
	}
	release := func() { pool.Close(); root.Close() }
	for i, dir := range []*os.File{root, pool} {
		if id, err := directoryMount(dir); err != nil || id != reg.mounts[i] {
			release()
			return nil, syscall.ENODEV
		}
	}
	store, err := persistentShares(app, reg, root, pool)
	if err == nil {
		err = serveProjectionFD(store, map[string]string{"reviewer": "reviewer", "member": "member"}, "/dev/fd/4")
	}
	if err != nil {
		release()
		return nil, err
	}
	app.health.sample = func() healthReading {
		r := healthReading{source: "pool", service: "critical", drive: "unknown", update: "unknown"}
		var stats unix.Statfs_t
		if !reg.mounted() || unix.Fstatfs(int(pool.Fd()), &stats) != nil {
			return r
		}
		r.capacity, r.available = int64(stats.Blocks), int64(stats.Bavail)
		if raw, err := os.ReadFile("/sys/block/md109/md/degraded"); err == nil {
			switch string(raw) {
			case "0\n":
				r.drive = "ok"
			case "1\n", "2\n", "3\n":
				r.drive = "critical"
			}
		}
		if _, _, failed, err := app.updates.media.Health(app.updates.running); err == nil {
			r.service, r.update = "ok", "ok"
			if failed {
				r.update = "warning"
			}
		}
		return r
	}
	return func() {
		store.closePendingUploads()
		release()
	}, nil
}
