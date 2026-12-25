package containers

import (
	"encoding/json"
	"strings"
	"testing"
)

const image = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
const minimal = `{"services":{"app":{"image":"` + image + `","platform":"linux/arm64"}}}`

func TestRestrictedCompose(t *testing.T) {
	catalog := strings.Replace(minimal, image, "registry.example.invalid/demo/gallery@sha256:8e0389c5eac17a7f7c2b869a946a844d5ca13cb74b7f4b25c20f13d47054d2df", 1)
	def, err := ParseDefinition(catalog)
	data, _ := json.Marshal(def)
	if err != nil || string(data) != catalog {
		t.Fatal("minimal catalog interchange did not round-trip")
	}
	guided := strings.Replace(minimal, `"platform"`, `"environment":{"INTERVAL_SECONDS":"5"},"platform"`, 1)
	text := "  " + strings.Replace(minimal, `"image"`, `"environment": { "INTERVAL_SECONDS": "5" }, "image"`, 1)
	a, errA := ParseDefinition(guided)
	b, errB := ParseDefinition(text)
	c, errC := ParseDefinition(minimal)
	if errA != nil || errB != nil || errC != nil || a.Revision() != b.Revision() || a.Revision() == c.Revision() || def.Revision() == c.Revision() {
		t.Fatal("canonical version mismatch")
	}
}

func TestPinnedRepositoryLength(t *testing.T) {
	const prefix = "registry.example.invalid/"
	for _, size := range []int{248, 249, 255, 256} {
		repo := prefix + strings.Repeat("x", size-len(prefix))
		text := strings.Replace(minimal, image, repo+"@"+image, 1)
		def, err := ParseDefinition(text)
		if (err == nil) != (size <= 255) || (err == nil && def.Services.App.Image != repo+"@"+image) {
			t.Fatalf("repository length %d: %v", size, err)
		}
	}
}

func TestRejectExtensionsAndAmbiguities(t *testing.T) {
	inputs := []string{minimal + "{}", "null", `{"services":null}`, strings.Repeat(" ", 4096) + minimal,
		strings.Replace(minimal, "linux/arm64", "linux/amd64", 1),
		strings.Replace(minimal, `"app"`, `"app":{},"app"`, 1),
		strings.Replace(minimal, `"app"`, `"App"`, 1),
		strings.Replace(minimal, `"services"`, `"include":"/etc/passwd","services"`, 1)}
	for _, value := range []string{"busybox:latest", "--privileged", "${IMAGE}", image + "a", strings.ToUpper(image), "localhost/tmp:latest@" + image, "../repo@" + image} {
		inputs = append(inputs, strings.Replace(minimal, image, value, 1))
	}
	for _, key := range []string{`"privileged":true`, `"devices":["/dev/vda"]`, `"volumes":["/var/run/docker.sock:/data:ro"]`,
		`"network_mode":"host"`, `"cap_add":["ALL"]`, `"env_file":".env"`, `"build":"."`, `"command":"echo"`, `"ports":["80:80"]`,
		`"environment":null`, `"environment":{"INTERVAL_SECONDS":"${HOME}"}`, `"environment":{"INTERVAL_SECONDS":"1","OTHER":"1"}`,
		`"image":"wrong"`, `"im\u0061ge":"wrong"`, `"IMAGE":"wrong"`, `"platform":null`} {
		inputs = append(inputs, strings.Replace(minimal, `"image"`, key+`,"image"`, 1))
	}
	for _, text := range inputs {
		if _, err := ParseDefinition(text); err == nil {
			t.Fatalf("accepted %.200s", text)
		}
	}
}
