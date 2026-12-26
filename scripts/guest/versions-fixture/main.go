// Run only inside the isolated Debian guest, without Docker access.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/Florian-Cullmann/runmybox/server/store/fixture"
	"github.com/Florian-Cullmann/runmybox/server/store/journal"
)

func main() {
	host, _ := os.Hostname()
	if host != "lima-review" || os.Geteuid() == 0 {
		os.Exit(1)
	}
	f, images, err := fixture.Versions(".", func(rev int) ([]byte, error) { return os.ReadFile(fmt.Sprintf("../journal-%d", rev)) })
	if err != nil {
		log.Fatal(err)
	}
	for name, obj := range map[string]any{"source.json": f.Source, "manifest.json": images} {
		raw, err := json.Marshal(obj)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(name, raw, 0600); err != nil {
			log.Fatal(err)
		}
	}
	initial := journal.Data{Records: []string{"Reading 1", "Reading 2"}, Interval: 5}
	if err := os.WriteFile("initial.json", initial.Encode(1), 0600); err != nil {
		log.Fatal(err)
	}
}
