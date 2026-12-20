package diff

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// miseMinimum extracts the top-level minimum mise version from config TOML.
func miseMinimum(raw string) (string, bool, error) {
	doc, err := decodeMiseSpike(raw)
	if err != nil {
		return "", false, err
	}
	value, ok := doc["min_version"]
	if !ok {
		return "", false, nil
	}
	version, ok := value.(string)
	if !ok {
		return "", false, fmt.Errorf("min_version must be a string")
	}
	return version, true, nil
}

// miseLock collects locked versions from [[tools.NAME]] entries. Multiple
// versions for one name are sorted and joined to make output deterministic.
func miseLock(raw string) (map[string]string, error) {
	doc, err := decodeMiseSpike(raw)
	if err != nil {
		return nil, err
	}
	value, ok := doc["tools"]
	if !ok {
		return map[string]string{}, nil
	}
	tools, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("tools must be a table")
	}
	result := make(map[string]string, len(tools))
	for _, name := range slices.Sorted(maps.Keys(tools)) {
		entries, ok := tools[name].([]any)
		if !ok {
			return nil, fmt.Errorf("tools.%s must use array-of-tables entries", name)
		}
		var versions []string
		for _, entry := range entries {
			table, ok := entry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("tools.%s entry must be a table", name)
			}
			version, ok := table["version"].(string)
			if !ok {
				return nil, fmt.Errorf("tools.%s entry must have a string version", name)
			}
			versions = append(versions, version)
		}
		slices.Sort(versions)
		result[name] = strings.Join(versions, ",")
	}
	return result, nil
}

func decodeMiseSpike(raw string) (map[string]any, error) {
	if !utf8.ValidString(raw) {
		return nil, fmt.Errorf("invalid UTF-8")
	}
	var doc map[string]any
	if err := toml.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("invalid TOML")
	}
	return doc, nil
}
