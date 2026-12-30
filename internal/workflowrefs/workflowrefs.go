package workflowrefs

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

// Change is a literal workflow step reference addition, removal, or edit.
type Change struct {
	Job    string
	Action string
	Before string
	After  string
}

// Issue describes incomplete workflow coverage. A nonempty Job identifies the
// affected job. Unreadable means the entire workflow snapshot could not parse.
type Issue struct {
	Job        string
	Unreadable bool
}

type groupKey struct {
	job    string
	action string
}

type snapshot struct {
	refs        map[groupKey][]string
	opaque      map[groupKey]bool
	unknownJobs map[string]bool
	issues      []Issue
}

// Compare extracts and compares literal step action references in one workflow file.
// A nil snapshot means that the file is absent on that side. The bool reports whether
// parsing or an unresolved step reference limited coverage.
func Compare(workflowPath string, before, after []byte) ([]Change, bool) {
	changes, issues := CompareDetailed(workflowPath, before, after)
	return changes, len(issues) != 0
}

// CompareDetailed compares one workflow file and identifies coverage gaps.
// A nil snapshot means that the file is absent on that side.
func CompareDetailed(workflowPath string, before, after []byte) ([]Change, []Issue) {
	if !InScope(workflowPath) {
		return nil, nil
	}
	old, oldUnreadable := parseSnapshot(before)
	newer, newUnreadable := parseSnapshot(after)
	if oldUnreadable || newUnreadable {
		return nil, []Issue{{Unreadable: true}}
	}
	return compareSnapshots(old, newer), mergeIssues(old.issues, newer.issues)
}

func mergeIssues(groups ...[]Issue) []Issue {
	jobs := make(map[string]bool)
	for _, issues := range groups {
		for _, issue := range issues {
			if issue.Unreadable {
				return []Issue{{Unreadable: true}}
			}
			jobs[issue.Job] = true
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	ordered := make([]string, 0, len(jobs))
	for job := range jobs {
		ordered = append(ordered, job)
	}
	sort.Strings(ordered)
	out := make([]Issue, 0, len(ordered))
	for _, job := range ordered {
		out = append(out, Issue{Job: job})
	}
	return out
}

func InScope(workflowPath string) bool {
	const prefix = ".github/workflows/"
	if !strings.HasPrefix(workflowPath, prefix) {
		return false
	}
	name := strings.TrimPrefix(workflowPath, prefix)
	if name == "" || strings.Contains(name, "/") || path.Base(name) != name {
		return false
	}
	return strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")
}

func parseSnapshot(data []byte) (snapshot, bool) {
	result := snapshot{
		refs:        make(map[groupKey][]string),
		opaque:      make(map[groupKey]bool),
		unknownJobs: make(map[string]bool),
	}
	if data == nil {
		return result, false
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return snapshot{}, true
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 {
		return snapshot{}, true
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return snapshot{}, true
	}
	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return snapshot{}, true
	}

	jobs, found, duplicate := mappingValue(root, "jobs")
	if duplicate || !found || jobs.Kind != yaml.MappingNode {
		return snapshot{}, true
	}
	// Bound repeated traversal of shared nodes. A small YAML file can alias
	// one large job or action many times.
	budget := max(1<<20, 16*len(data))
	seenJobs := make(map[string]bool)
	for index := 0; index+1 < len(jobs.Content); index += 2 {
		jobName := jobs.Content[index]
		job := aliasTarget(jobs.Content[index+1])
		budget -= len(job.Content)
		if budget < 0 {
			return snapshot{}, true
		}
		if jobName.Kind != yaml.ScalarNode || jobName.Tag != "!!str" || jobName.Value == "" {
			return snapshot{}, true
		}
		if seenJobs[jobName.Value] {
			return snapshot{}, true
		}
		seenJobs[jobName.Value] = true
		if job.Kind != yaml.MappingNode {
			result.issues = append(result.issues, Issue{Job: jobName.Value})
			result.unknownJobs[jobName.Value] = true
			continue
		}

		_, reusable, duplicate := mappingValue(job, "uses")
		if duplicate {
			result.issues = append(result.issues, Issue{Job: jobName.Value})
			result.unknownJobs[jobName.Value] = true
			continue
		}
		if reusable {
			continue
		}
		steps, found, duplicate := mappingValue(job, "steps")
		if duplicate {
			result.issues = append(result.issues, Issue{Job: jobName.Value})
			result.unknownJobs[jobName.Value] = true
			continue
		}
		if !found {
			continue
		}
		if steps.Kind != yaml.SequenceNode {
			result.issues = append(result.issues, Issue{Job: jobName.Value})
			result.unknownJobs[jobName.Value] = true
			continue
		}
		for _, item := range steps.Content {
			item = aliasTarget(item)
			budget -= 1 + len(item.Content)
			if budget < 0 {
				return snapshot{}, true
			}
			if item.Kind != yaml.MappingNode {
				result.issues = append(result.issues, Issue{Job: jobName.Value})
				result.unknownJobs[jobName.Value] = true
				continue
			}
			uses, found, duplicate := mappingValue(item, "uses")
			if duplicate {
				result.issues = append(result.issues, Issue{Job: jobName.Value})
				result.unknownJobs[jobName.Value] = true
				continue
			}
			if !found {
				continue
			}
			if uses.Kind != yaml.ScalarNode || uses.Tag != "!!str" {
				result.issues = append(result.issues, Issue{Job: jobName.Value})
				result.unknownJobs[jobName.Value] = true
				continue
			}
			reference := uses.Value
			budget -= len(reference)
			if budget < 0 {
				return snapshot{}, true
			}
			if isExcluded(reference) {
				continue
			}
			if strings.Contains(reference, "${{") {
				result.issues = append(result.issues, Issue{Job: jobName.Value})
				// Whitespace inside an expression does not obscure the action path.
				action, _, hasRef := strings.Cut(reference, "@")
				if hasRef && validAction(action) {
					result.opaque[groupKey{job: jobName.Value, action: action}] = true
				} else {
					result.unknownJobs[jobName.Value] = true
				}
				continue
			}
			action, ref, ok := splitReference(reference)
			if !ok {
				result.issues = append(result.issues, Issue{Job: jobName.Value})
				result.unknownJobs[jobName.Value] = true
				continue
			}
			key := groupKey{job: jobName.Value, action: action}
			result.refs[key] = append(result.refs[key], ref)
		}
	}
	return result, false
}

// Follow a single YAML alias at a structural boundary. The caller checks
// the target kind without recursively expanding its children.
func aliasTarget(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return node.Alias
	}
	return node
}

func mappingValue(node *yaml.Node, name string) (*yaml.Node, bool, bool) {
	var value *yaml.Node
	found := false
	for index := 0; index+1 < len(node.Content); index += 2 {
		key := node.Content[index]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Value != name {
			continue
		}
		if found {
			return value, true, true
		}
		value = aliasTarget(node.Content[index+1])
		found = true
	}
	return value, found, false
}

func isExcluded(reference string) bool {
	return strings.HasPrefix(reference, "./") ||
		strings.HasPrefix(reference, "../") ||
		strings.HasPrefix(reference, "docker://")
}

func splitReference(reference string) (action, ref string, ok bool) {
	separator := strings.IndexByte(reference, '@')
	if separator <= 0 || separator == len(reference)-1 || strings.IndexByte(reference[separator+1:], '@') >= 0 || strings.IndexFunc(reference, unicode.IsSpace) >= 0 {
		return "", "", false
	}
	action = reference[:separator]
	ref = reference[separator+1:]
	if !validAction(action) {
		return "", "", false
	}
	return action, ref, true
}

var actionIdentity = regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+(/|$)`)

func validAction(action string) bool {
	return actionIdentity.MatchString(action) && fs.ValidPath(action) && !strings.ContainsAny(action, "@$\\") && strings.IndexFunc(action, unicode.IsSpace) < 0
}

func compareSnapshots(before, after snapshot) []Change {
	keys := make(map[groupKey]struct{}, len(before.refs)+len(after.refs))
	for key := range before.refs {
		keys[key] = struct{}{}
	}
	for key := range after.refs {
		keys[key] = struct{}{}
	}
	ordered := make([]groupKey, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].job != ordered[j].job {
			return ordered[i].job < ordered[j].job
		}
		return ordered[i].action < ordered[j].action
	})

	changes := make([]Change, 0)
	for _, key := range ordered {
		oldRefs, newRefs := unmatchedRefs(before.refs[key], after.refs[key])
		if len(oldRefs) == 1 && len(newRefs) == 1 {
			if before.opaque[key] || after.opaque[key] {
				continue
			}
			changes = append(changes, Change{
				Job: key.job, Action: key.action, Before: oldRefs[0], After: newRefs[0],
			})
			continue
		}
		// Only the opposite snapshot can hide a match for an unmatched literal.
		if after.unknownJobs[key.job] || after.opaque[key] {
			oldRefs = nil
		}
		if before.unknownJobs[key.job] || before.opaque[key] {
			newRefs = nil
		}
		for _, ref := range oldRefs {
			changes = append(changes, Change{Job: key.job, Action: key.action, Before: ref})
		}
		for _, ref := range newRefs {
			changes = append(changes, Change{Job: key.job, Action: key.action, After: ref})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return changes
}

func unmatchedRefs(before, after []string) ([]string, []string) {
	afterIndices := make(map[string][]int, len(after))
	for index, ref := range after {
		afterIndices[ref] = append(afterIndices[ref], index)
	}
	matchedAfter := make([]bool, len(after))
	unmatchedBefore := make([]string, 0, len(before))
	for _, ref := range before {
		indices := afterIndices[ref]
		if len(indices) == 0 {
			unmatchedBefore = append(unmatchedBefore, ref)
			continue
		}
		index := indices[0]
		afterIndices[ref] = indices[1:]
		matchedAfter[index] = true
	}
	unmatchedAfter := make([]string, 0, len(after))
	for index, ref := range after {
		if !matchedAfter[index] {
			unmatchedAfter = append(unmatchedAfter, ref)
		}
	}
	return unmatchedBefore, unmatchedAfter
}
