// Generate the isolated review cache as an unprivileged user in Debian.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/Florian-Cullmann/runmybox/server/store/fixture"
)

func main() {
	host, _ := os.Hostname()
	if host != "lima-review" || os.Geteuid() == 0 {
		os.Exit(1)
	}
	binary, err := os.ReadFile("../sample")
	if err != nil {
		log.Fatal(err)
	}
	f, err := fixture.New(".", binary)
	if err != nil {
		log.Fatal(err)
	}
	data, err := json.Marshal(f.Source)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("source.json", data, 0600); err != nil {
		log.Fatal(err)
	}
	manifest := fmt.Sprintf(`[{"Config":"images/%s","RepoTags":[],"Layers":["images/%s"]}]`, f.Image[7:], f.Layer[7:])
	if err := os.WriteFile("manifest.json", []byte(manifest), 0600); err != nil {
		log.Fatal(err)
	}
	fmt.Println(f.Image, f.Layer)
}
