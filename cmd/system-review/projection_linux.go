//go:build deployment_review

package main

import "os"

func init() {
	if len(os.Args) == 2 && os.Args[1] == "resume" {
		projection = os.NewFile(3, "pre-mounted deployment review view")
	}
}
