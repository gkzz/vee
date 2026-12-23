package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gkzz/vee/internal/diff"
)

// Decode exact keys once. Unmarshalling into structs would accept case
// variants, duplicate keys and null booleans.
func applySettings(options *diff.Options, raw string) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	enabled := map[string]bool{}
	if err := readSettingsObject(dec, "root", enabled); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected content after settings")
	}

	options.MiseMinVersion = options.MiseMinVersion || enabled["minVersion"]
	if !options.MiseLock {
		options.MiseLockExpanded = options.MiseLockExpanded || enabled["lockfile"]
	}
	return nil
}

func readSettingsObject(dec *json.Decoder, name string, enabled map[string]bool) error {
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("expected %s object at byte %d", name, dec.InputOffset())
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return fmt.Errorf("expected key in %s", name)
		}
		if seen[key] {
			return fmt.Errorf("duplicate %s key %q", name, key)
		}
		seen[key] = true
		switch {
		case name == "root" && key == "managers",
			name == "managers" && key == "mise",
			name == "mise" && (key == "minVersion" || key == "lockfile"):
			if err := readSettingsObject(dec, key, enabled); err != nil {
				return err
			}
		case (name == "minVersion" || name == "lockfile") && key == "enabled":
			value, err := dec.Token()
			if err != nil {
				return err
			}
			flag, ok := value.(bool)
			if !ok {
				return fmt.Errorf("%s.enabled must be boolean", name)
			}
			enabled[name] = flag
		default:
			return fmt.Errorf("unknown %s key %q", name, key)
		}
	}
	_, err := dec.Token()
	return err
}
