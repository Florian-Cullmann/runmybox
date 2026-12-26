package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

const marker = "/state/identity"

func identity() string {
	return fmt.Sprintf("Service %d\n", os.Geteuid())
}

// The scratch image has an empty, read-only /state by default. A private
// mount belongs to this UID. Never truncate or replace an existing marker.
func storage() string {
	data, err := os.ReadFile(marker)
	if err == nil && string(data) == identity() {
		return "mounted"
	}
	if os.IsNotExist(err) {
		return "detached"
	}
	return "invalid"
}

func prepareStorage() {
	switch storage() {
	case "mounted":
		fmt.Println("retained")
		return
	case "detached":
		file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			break
		}
		_, err = file.WriteString(identity())
		if closeErr := file.Close(); err == nil && closeErr == nil {
			fmt.Println("created")
			return
		}
	}
	fmt.Println("storageError")
	os.Exit(1)
}

// Invoked as a second unprivileged process inside this service. Report
// only the numeric identity and a result code, never file or HTTP content.
func console(operation string) {
	switch operation {
	case "health":
		client := http.Client{Timeout: time.Second}
		res, err := client.Get("http://127.0.0.1:8080/health")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				fmt.Println(os.Geteuid(), "healthy")
				return
			}
		}
	case "storage":
		fmt.Println(os.Geteuid(), storage())
		return
	}
	os.Exit(1)
}
