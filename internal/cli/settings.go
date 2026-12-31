package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/custommanager"
	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

type projectSettings struct {
	customManagers []custommanager.Rule
	compiled       []custommanager.Manager
	mise           struct {
		taskTools, minVersion, lockfile bool
		hasLockfileDirectories          bool
		lockfileDirectories             []string
	}
	githubActionsStep   bool
	dockerfileBaseImage bool
}

func resolveSettings(options diff.Options, raw string) (diff.Options, error) {
	settings, err := parseSettings(raw)
	if err != nil {
		return diff.Options{}, err
	}
	return settings.resolve(options), nil
}

func (settings projectSettings) resolve(options diff.Options) diff.Options {
	options.CustomManagers = settings.compiled
	options.MiseMinVersion = options.MiseMinVersion || settings.mise.minVersion
	options.MiseTaskTools = options.MiseTaskTools || settings.mise.taskTools
	options.GitHubActions = options.GitHubActions || settings.githubActionsStep
	options.Dockerfile = options.Dockerfile || settings.dockerfileBaseImage
	if !options.MiseLock {
		options.MiseLockExpanded = options.MiseLockExpanded || settings.mise.lockfile
		if len(options.MiseLockDirs) == 0 {
			options.MiseLockDirs = slices.Clone(settings.mise.lockfileDirectories)
		}
	}
	return options
}

// Struct unmarshalling accepts case variants, duplicate keys and null booleans.
// Check exact keys while reading each object.
func parseSettings(raw string) (projectSettings, error) {
	if err := diff.ValidateJSONText(raw); err != nil {
		return projectSettings{}, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	var settings projectSettings
	if err := readSettingsObject(dec, "root", &settings); err != nil {
		return projectSettings{}, err
	}
	if settings.mise.hasLockfileDirectories && !settings.mise.lockfile {
		return projectSettings{}, fmt.Errorf("mise.lockfile.directories requires mise.lockfile.enabled to be true")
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
		case name == "root" && key == "customManagers":
			rules, err := readCustomManagers(dec)
			if err != nil {
				return err
			}
			settings.customManagers = rules
			settings.compiled, err = custommanager.Compile(rules)
			if err != nil {
				return err
			}
		case name == "root" && key == "managers",
			name == "managers" && key == "mise",
			name == "managers" && key == "github-actions",
			name == "managers" && key == "dockerfile",
			name == "mise" && (key == "taskTools" || key == "minVersion" || key == "lockfile"),
			name == "github-actions" && key == "step",
			name == "dockerfile" && key == "baseImage":
			if err := readSettingsObject(dec, key, settings); err != nil {
				return err
			}
		case (name == "taskTools" || name == "minVersion" || name == "lockfile" || name == "step" || name == "baseImage") && key == "enabled":
			value, err := dec.Token()
			if err != nil {
				return err
			}
			flag, ok := value.(bool)
			if !ok {
				return fmt.Errorf("%s.enabled must be boolean", name)
			}
			switch name {
			case "lockfile":
				settings.mise.lockfile = flag
			case "minVersion":
				settings.mise.minVersion = flag
			case "taskTools":
				settings.mise.taskTools = flag
			case "step":
				settings.githubActionsStep = flag
			case "baseImage":
				settings.dockerfileBaseImage = flag
			}
		case name == "lockfile" && key == "directories":
			directories, err := readSettingsDirectories(dec)
			if err != nil {
				return err
			}
			settings.mise.hasLockfileDirectories = true
			settings.mise.lockfileDirectories = directories
		default:
			return fmt.Errorf("unknown %s key %q", name, key)
		}
	}
	_, err := dec.Token()
	return err
}

func readSettingsDirectories(dec *json.Decoder) ([]string, error) {
	token, err := dec.Token()
	if err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("mise.lockfile.directories must be an array of repository-relative directories")
	}
	var directories []string
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		directory, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("mise.lockfile.directories entries must be strings")
		}
		directory = strings.TrimSuffix(directory, "/")
		if !report.ValidMiseLockDir(directory) {
			return nil, fmt.Errorf("invalid mise.lockfile directory %q", directory)
		}
		directories = append(directories, directory)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	slices.Sort(directories)
	return slices.Compact(directories), nil
}

func readCustomManagers(dec *json.Decoder) ([]custommanager.Rule, error) {
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return nil, fmt.Errorf("customManagers must be an array")
	}
	var rules []custommanager.Rule
	for dec.More() {
		i := len(rules)
		if token, err := dec.Token(); err != nil || token != json.Delim('{') {
			return nil, fmt.Errorf("customManagers[%d] must be an object", i)
		}
		rule := custommanager.Rule{CustomType: custommanager.Regex}
		fields := map[string]*string{
			"name":         &rule.Name,
			"customType":   &rule.CustomType,
			"filePattern":  &rule.FilePattern,
			"matchPattern": &rule.MatchPattern,
		}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			field, ok := key.(string)
			dst := fields[field]
			if !ok || dst == nil {
				return nil, fmt.Errorf("customManagers[%d] has an unknown or duplicate field", i)
			}
			value, err := dec.Token()
			s, ok := value.(string)
			if err != nil || !ok {
				return nil, fmt.Errorf("customManagers[%d].%s must be a string", i, field)
			}
			*dst = s
			delete(fields, field)
		}
		delete(fields, "customType") // Only required fields must have been consumed.
		if len(fields) != 0 {
			return nil, fmt.Errorf("customManagers[%d] requires name, filePattern and matchPattern", i)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return rules, nil
}
