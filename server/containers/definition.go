// Package containers defines the disposable guest's restricted Compose profile.
package containers

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

type Definition struct {
	Services struct {
		App Service `json:"app"`
	} `json:"services"`
}

type Service struct {
	Image       string       `json:"image"`
	Platform    string       `json:"platform"`
	Environment *Environment `json:"environment,omitempty"`
}

type Environment struct {
	Interval string `json:"INTERVAL_SECONDS"`
}

var (
	localID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	pinned  = regexp.MustCompile(`^([a-z0-9]+(-[a-z0-9]+)*\.)+[a-z]+(/[a-z0-9]+([._-][a-z0-9]+)*)+@sha256:[0-9a-f]{64}$`)
	invalid = errors.New("unsupported container definition")
)

// Decode only the named keys, once, with exact spelling. Decoding straight
// into Go structs also accepts case aliases, duplicate keys and null.
func object(data []byte, fields map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if first, err := d.Token(); err != nil || first != json.Delim('{') {
		return invalid
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		field := fields[name]
		if err != nil || !ok || field == nil {
			return invalid
		}
		delete(fields, name)
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) || json.Unmarshal(value, field) != nil {
			return invalid
		}
	}
	if end, err := d.Token(); err != nil || end != json.Delim('}') {
		return invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return invalid
	}
	return nil
}

// ParseDefinition is syntax and policy validation only. A digest here proves
// neither provenance nor local image availability nor permission to install.
func ParseDefinition(text string) (Definition, error) {
	var def Definition
	var services, app, env json.RawMessage
	s := &def.Services.App
	if len(text) > 4096 ||
		object([]byte(text), map[string]any{"services": &services}) != nil ||
		object(services, map[string]any{"app": &app}) != nil ||
		object(app, map[string]any{"image": &s.Image, "platform": &s.Platform, "environment": &env}) != nil ||
		len(s.Image) > 255+len("@sha256:")+64 || !(localID.MatchString(s.Image) || pinned.MatchString(s.Image)) || s.Platform != "linux/arm64" {
		return Definition{}, invalid
	}
	if env != nil {
		var n string
		if object(env, map[string]any{"INTERVAL_SECONDS": &n}) != nil || (n != "1" && n != "5" && n != "10") {
			return Definition{}, invalid
		}
		s.Environment = &Environment{n}
	}
	return def, nil
}

func (def Definition) Revision() string {
	data, _ := json.Marshal(def)
	return fmt.Sprintf("sha256:%x", sha256.Sum256(data))
}
