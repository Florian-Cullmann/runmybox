// No external interface. The guest probes from inside the service namespace.
package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Florian-Cullmann/runmybox/server/store/fixture"
)

func main() {
	started := time.Now()
	interval, _ := strconv.Atoi(os.Getenv("INTERVAL_SECONDS"))
	if interval != 1 && interval != 5 && interval != 10 {
		os.Exit(1)
	}
	note, _ := os.Open("/data/field-notes/note.txt")
	serveWeb(started, interval, note != nil)
	http.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		access := "none"
		var content [32]byte
		if n, _ := note.ReadAt(content[:], 0); string(content[:n]) == "Field notes.\n" {
			access = "read"
		}
		fmt.Fprintf(w, "%s %d %d %s", fixture.Version, int(time.Since(started).Seconds())/interval, interval, access)
	})
	if http.ListenAndServe("127.0.0.1:8080", nil) != nil {
		os.Exit(1)
	}
}
