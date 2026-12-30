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
	return base == "mise.toml" || base == ".mise.toml" || name == miseConfigPath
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
	if opts.MiseTaskTools {
		result.tasks, _ = doc["tasks"].(map[string]any)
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
		issues = append(issues, ComparisonIssue{Code: "unsupportedMiseDeclaration", Message: fmt.Sprintf("Cannot compare tools.%s because its value is an array or an unsupported table.", label)})
	}
	return issues
}

// A missing tools key contributes no requests. Invalid containers exclude
// the task on both sides, including any individual invalid requests.
func taskTools(task any) (map[string]any, bool) {
	table, _ := task.(map[string]any)
	value, present := table["tools"]
	tools, valid := value.(map[string]any)
	return tools, !present || valid
}

func taskVersion(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", true // TOML has no null, so the request is absent.
	case string:
		return v, true
	case map[string]any:
		return miseToolVersion(v)
	default:
		return "", false
	}
}

func orderedNames(a, b map[string]any) []string {
	names := slices.AppendSeq(slices.Collect(maps.Keys(a)), maps.Keys(b))
	slices.Sort(names)
	return slices.Compact(names)
}

// A single task name can repeat in many messages across multiple manifests.
const taskDiagnosticLimit = 32 << 20

func compareTasks(path string, before, after map[string]any, bytesLeft *int) ([]RequirementChange, []ComparisonIssue, error) {
	var rows []RequirementChange
	var issues []ComparisonIssue
	unsupported := func(task string, depName *string, format string, names ...any) error {
		message := fmt.Sprintf(format, names...)
		if len(message) > *bytesLeft {
			return fmt.Errorf("mise task diagnostic messages exceed the %d MiB limit", taskDiagnosticLimit>>20)
		}
		*bytesLeft -= len(message)
		issues = append(issues, ComparisonIssue{
			Code:    "miseTaskToolsUnsupported",
			Message: message,
			Task:    &task,
			DepName: depName,
		})
		return nil
	}
	for _, task := range orderedNames(before, after) {
		old, okOld := taskTools(before[task])
		next, okNext := taskTools(after[task])
		if !okOld || !okNext {
			if err := unsupported(task, nil, "Cannot compare task %q because tools must be a table.", task); err != nil {
				return nil, nil, err
			}
			continue
		}
		for _, name := range orderedNames(old, next) {
			a, okA := taskVersion(old[name])
			b, okB := taskVersion(next[name])
			if !okA || !okB {
				if err := unsupported(task, &name, "Cannot compare task %q tool %q. Expected a version string or a table with string version and optional string minimum_release_age.", task, name); err != nil {
					return nil, nil, err
				}
				continue
			}
			if old[name] != nil && next[name] != nil && a == b {
				continue
			}
			row := RequirementChange{Path: path, Task: task, Module: name, Before: a, After: b}
			if old[name] != nil {
				row.BeforeType = "taskTools"
			}
			if next[name] != nil {
				row.AfterType = "taskTools"
			}
			rows = append(rows, row)
		}
	}
	return rows, issues, nil
}
