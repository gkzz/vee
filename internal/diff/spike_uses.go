package diff

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// workflowUses collects remotely referenced actions and reusable workflows from
// jobs.*.uses and jobs.*.steps[].uses. Local actions and Docker images are not
// GitHub repository refs and are ignored.
func workflowUses(raw string) (map[string]string, error) {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &root); err != nil {
		return nil, fmt.Errorf("parse workflow: %w", err)
	}
	result := make(map[string]map[string]bool)
	if len(root.Content) == 0 {
		return map[string]string{}, nil
	}
	jobs := yamlField(root.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return map[string]string{}, nil
	}
	for i := 1; i < len(jobs.Content); i += 2 {
		job := jobs.Content[i]
		if job.Kind != yaml.MappingNode {
			continue
		}
		if use := yamlField(job, "uses"); use != nil {
			if err := addWorkflowUse(result, use.Value); err != nil {
				return nil, err
			}
		}
		steps := yamlField(job, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			if step.Kind != yaml.MappingNode {
				continue
			}
			use := yamlField(step, "uses")
			if use != nil {
				if err := addWorkflowUse(result, use.Value); err != nil {
					return nil, err
				}
			}
		}
	}
	out := make(map[string]string, len(result))
	for name, refs := range result {
		ordered := make([]string, 0, len(refs))
		for ref := range refs {
			ordered = append(ordered, ref)
		}
		sort.Strings(ordered)
		out[name] = strings.Join(ordered, ",")
	}
	return out, nil
}

func addWorkflowUse(result map[string]map[string]bool, value string) error {
	if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "$/") || strings.HasPrefix(value, "docker://") {
		return nil
	}
	name, ref, ok := strings.Cut(value, "@")
	if !ok || name == "" || ref == "" {
		return fmt.Errorf("invalid remote action reference %q", value)
	}
	if result[name] == nil {
		result[name] = make(map[string]bool)
	}
	result[name][ref] = true
	return nil
}
