package diff

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

// IsMisePath matches Git paths without applying mise configuration discovery.
func IsMisePath(name string) bool {
	base := path.Base(name)
	return base == "mise.toml" || base == ".mise.toml" || name == ".config/mise/config.toml"
}

var miseMinimum = dependency{"minimum", "mise"}

func (opts Options) miseDeclarations(raw string, result *manifestDeclarations) error {
	if !utf8.ValidString(raw) {
		return fmt.Errorf("invalid UTF-8")
	}
	var doc map[string]any
	if err := toml.Unmarshal([]byte(raw), &doc); err != nil {
		// Parser messages may include values from unrelated fields such as env.
		if parseErr, ok := err.(*toml.DecodeError); ok {
			line, column := parseErr.Position()
			return fmt.Errorf("TOML syntax error at line %d, column %d", line, column)
		}
		return fmt.Errorf("cannot decode TOML")
	}
	if minimum, exists := doc["min_version"]; opts.MiseMinVersion && exists {
		if version, ok := minimum.(string); ok {
			result.versions[miseMinimum] = version
		} else {
			result.invalidMinimum = true
		}
	}
	value, exists := doc["tools"]
	if !exists {
		return nil
	}
	tools, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("tools must be a table")
	}
	for _, key := range slices.Sorted(maps.Keys(tools)) {
		switch v := tools[key].(type) {
		case string:
			result.versions[dependency{"tools", key}] = v
		case map[string]any:
			if version, ok := miseToolVersion(v); ok {
				result.versions[dependency{"tools", key}] = version
			} else {
				result.unsupported = append(result.unsupported, key)
			}
		case []any, []map[string]any:
			result.unsupported = append(result.unsupported, key)
		default:
			return fmt.Errorf("expected a string for tool %q", key)
		}
	}
	return nil
}

func miseToolVersion(table map[string]any) (string, bool) {
	version, ok := table["version"].(string)
	if !ok {
		return "", false
	}
	switch len(table) {
	case 1:
		return version, true
	case 2:
		_, hasAge := table["minimum_release_age"].(string)
		return version, hasAge
	default:
		return "", false
	}
}

func miseIssues(before, after []string) []ComparisonIssue {
	keys := append(before, after...)
	slices.Sort(keys)
	var issues []ComparisonIssue
	for _, key := range slices.Compact(keys) {
		label := strconv.Quote(key)
		if key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == "" {
			label = key
		}
		issues = append(issues, ComparisonIssue{"unsupportedMiseDeclaration", fmt.Sprintf("Cannot compare tools.%s because its value is an array or an unsupported table.", label)})
	}
	return issues
}
