package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gkzz/vee/internal/diff"
)

type projectSettings struct {
	mise struct{ minVersion, lockfile bool }
}

func resolveSettings(options diff.Options, raw string) (diff.Options, error) {
	settings, err := parseSettings(raw)
	if err != nil {
		return diff.Options{}, err
	}
	options.MiseMinVersion = options.MiseMinVersion || settings.mise.minVersion
	if !options.MiseLock {
		options.MiseLockExpanded = options.MiseLockExpanded || settings.mise.lockfile
	}
	return options, nil
}

// Struct unmarshalling accepts case variants, duplicate keys and null booleans.
// Check exact keys while reading each object.
func parseSettings(raw string) (projectSettings, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	var settings projectSettings
	if err := readSettingsObject(dec, "root", &settings); err != nil {
		return projectSettings{}, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return projectSettings{}, fmt.Errorf("unexpected content after settings")
	}
	return settings, nil
}

func readSettingsObject(dec *json.Decoder, name string, settings *projectSettings) error {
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
			if err := readSettingsObject(dec, key, settings); err != nil {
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
			if name == "lockfile" {
				settings.mise.lockfile = flag
			} else {
				settings.mise.minVersion = flag
			}
		default:
			return fmt.Errorf("unknown %s key %q", name, key)
		}
	}
	_, err := dec.Token()
	return err
}
