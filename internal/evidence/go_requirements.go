package evidence

import (
	"fmt"
	"go/version"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

type GoRequirement struct {
	GoVersion  string    `json:"go_version,omitempty"`
	Source     string    `json:"source"`
	AcquiredAt time.Time `json:"acquired_at"`
	ModID      string    `json:"mod_id"`
}

func ReadGoRequirements(file string, now time.Time) (map[Coordinate]GoRequirement, error) {
	var input struct {
		Schema  int `json:"schema"`
		Modules []struct {
			Module     string    `json:"module"`
			Version    string    `json:"version"`
			GoMod      string    `json:"go_mod"`
			Source     string    `json:"source"`
			AcquiredAt time.Time `json:"acquired_at"`
		} `json:"modules"`
	}
	data, err := readLocalEvidence(file)
	if err != nil {
		return nil, err
	}
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Schema != 1 || input.Modules == nil {
		return nil, fmt.Errorf("invalid Go evidence header")
	}
	requirements := make(map[Coordinate]GoRequirement, len(input.Modules))
	for _, record := range input.Modules {
		key := Coordinate{record.Module, record.Version}
		_, duplicate := requirements[key]
		switch {
		case duplicate:
			return nil, fmt.Errorf("duplicate Go evidence for %q@%q", key.Module, key.Version)
		case !Supported(key.Module, key.Version):
			return nil, fmt.Errorf("invalid module coordinate in Go evidence for %q@%q", key.Module, key.Version)
		case strings.TrimSpace(record.Source) == "":
			return nil, fmt.Errorf("missing source in Go evidence for %q@%q", key.Module, key.Version)
		case record.AcquiredAt.IsZero():
			return nil, fmt.Errorf("acquired_at is required in Go evidence for %q@%q", key.Module, key.Version)
		case record.AcquiredAt.After(now):
			return nil, fmt.Errorf("acquired_at is in the future for Go evidence at %q@%q", key.Module, key.Version)
		}
		manifest, err := modfile.ParseLax(key.Module+"@"+key.Version, []byte(record.GoMod), nil)
		if err != nil {
			return nil, err
		}
		if manifest.Module == nil || manifest.Module.Mod.Path != key.Module {
			return nil, fmt.Errorf("Go evidence module directive does not match %q@%q", key.Module, key.Version)
		}
		observation := GoRequirement{
			Source: record.Source, AcquiredAt: record.AcquiredAt, ModID: ID([]byte(record.GoMod)),
		}
		if manifest.Go != nil {
			// ParseLax can rewrite legacy Go versions. Check the original directive.
			line := manifest.Go.Syntax
			rawVersion := strings.TrimSpace(strings.TrimPrefix(record.GoMod[line.Start.Byte:line.End.Byte], "go"))
			if rawVersion != manifest.Go.Version || !version.IsValid("go"+rawVersion) {
				return nil, fmt.Errorf("invalid Go version in evidence for %q@%q", key.Module, key.Version)
			}
			observation.GoVersion = manifest.Go.Version
		}
		requirements[key] = observation
	}
	return requirements, nil
}
