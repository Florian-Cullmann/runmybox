package main

import (
	"fmt"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/containers"
)

// No port publication, namespace privileges, shell or arguments from the
// browser. Read only the page served on loopback inside this instance.
func (storeRuntime) WebResponse(i containers.Instance) (string, error) {
	user := fmt.Sprintf("%d:%d", i.UID, i.UID)
	return diagnostic(2*time.Second, "exec", "--user", user, prefix+i.ID, "/sample", "web")
}
