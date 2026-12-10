// Package config provides small YAML configuration helpers shared by services.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"

	"gopkg.in/yaml.v3"
)

type Duration time.Duration

func (d Duration) Duration() time.Duration { return time.Duration(d) }

func (d *Duration) UnmarshalText(text []byte) error {
	parsed, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("parse duration %q: %w", string(text), err)
	}
	*d = Duration(parsed)
	return nil
}

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.ScalarNode {
		return fmt.Errorf("duration must be a scalar")
	}
	return d.UnmarshalText([]byte(value.Value))
}

// Validator is implemented by service configurations that validate themselves
// after file and environment loading has completed.
type Validator interface {
	Validate() error
}

// Load decodes one YAML document into out, applies explicitly tagged
// environment variable overrides, and then invokes out when it implements
// Validator. Unknown YAML fields are rejected. The caller may pass a
// pre-initialized out to provide defaults; explicitly present YAML values
// override those defaults.
func Load(path string, out any) error {
	if err := validateOutput(out); err != nil {
		return fmt.Errorf("load config %q: %w", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config %q: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	decodeErr := decoder.Decode(out)
	if decodeErr != nil {
		if !errors.Is(decodeErr, io.EOF) {
			return fmt.Errorf("parse config %q: %w", path, decodeErr)
		}
	} else {
		var extra any
		if err := decoder.Decode(&extra); err == nil {
			return fmt.Errorf("parse config %q: multiple YAML documents are not supported", path)
		} else if !errors.Is(err, io.EOF) {
			return fmt.Errorf("parse config %q: %w", path, err)
		}
	}
	if err := applyEnvOverrides(out); err != nil {
		return fmt.Errorf("apply environment overrides for config %q: %w", path, err)
	}
	if validator, ok := out.(Validator); ok {
		if err := validator.Validate(); err != nil {
			return fmt.Errorf("validate config %q: %w", path, err)
		}
	}
	return nil
}

func validateOutput(out any) error {
	if out == nil {
		return errors.New("config output must be a non-nil pointer")
	}
	value := reflect.ValueOf(out)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return errors.New("config output must be a non-nil pointer")
	}
	return nil
}
