// A generated scratch image serves only a loopback probe in its own network
// namespace. Report outcomes, never file contents. Keep an open descriptor
// for testing withdrawal while a reader is active.
package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

func main() {
	if len(os.Args) == 2 {
		console(os.Args[1])
		return
	}
	if os.Getenv("PRIVATE_STATE") == "1" {
		prepareStorage()
	}
	interval, _ := strconv.Atoi(os.Getenv("INTERVAL_SECONDS"))
	if interval <= 0 {
		interval = 1
	}
	var ticks atomic.Uint64
	go func() {
		for range time.Tick(time.Duration(interval) * time.Second) {
			if ticks.Add(1)%10 == 0 {
				fmt.Println("heartbeat")
			}
		}
	}()
	note, _ := os.Open("/data/note.txt")
	http.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		var buf [64]byte
		n, _ := note.ReadAt(buf[:], 0)
		access := "none"
		if string(buf[:n]) == "Field notes.\n" {
			access = "read"
			if file, err := os.OpenFile("/data/note.txt", os.O_WRONLY, 0); err == nil {
				file.Close()
				access = "write"
			}
		}
		fmt.Fprintf(w, "%d %s %d", ticks.Load(), access, interval)
	})
	fmt.Println("started")
	if err := http.ListenAndServe("127.0.0.1:8080", nil); err != nil {
		os.Exit(1)
	}
}
