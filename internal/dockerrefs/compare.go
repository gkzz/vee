// Package dockerrefs compares literal external image references in Dockerfiles.
package dockerrefs

import (
	"bufio"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Change records one changed external image declaration. An empty Before or
// After indicates a removal or addition.
type Change struct {
	Stage  string
	Before string
	After  string
}

// Issue records an unresolved or unsupported FROM instruction. Stage is empty
// when the parser cannot establish a named stage.
type Issue struct {
	Stage string
}

type imageRef struct {
	stage string
	named bool
	image string
	repo  string
}

type heredocEnd struct {
	word     string
	stripTab bool
}

// InScope reports whether file is a Dockerfile whose base images are compared.
func InScope(file string) bool {
	base := path.Base(file)
	if strings.HasSuffix(base, ".dockerignore") {
		return false
	}
	return base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.")
}

// Compare parses two Dockerfile snapshots and compares their external images.
// A nil snapshot represents a file that did not exist. The boolean is true if
// either snapshot contains an unresolved or unsupported FROM instruction.
func Compare(file string, before, after []byte) (changes []Change, incomplete bool) {
	changes, issues := CompareDetailed(file, before, after)
	return changes, len(issues) != 0
}

// CompareDetailed compares literal external images and reports unresolved
// FROM instructions with any known stage alias. A nil snapshot means that the
// file did not exist. Files outside the Dockerfile scope produce no results.
func CompareDetailed(file string, before, after []byte) ([]Change, []Issue) {
	if !InScope(file) {
		return nil, nil
	}
	left, leftIssues, leftComplete := parse(before)
	right, rightIssues, rightComplete := parse(after)
	issues := mergeIssues(leftIssues, rightIssues)
	blockedStages := make(map[string]bool, len(issues))
	for _, issue := range issues {
		if issue.Stage != "" {
			blockedStages[strings.ToLower(issue.Stage)] = true
		}
	}
	changes := match(left, right)
	filtered := changes[:0]
	for _, change := range changes {
		// A truncated snapshot cannot establish absence on that side.
		if (!leftComplete && change.Before == "") || (!rightComplete && change.After == "") {
			continue
		}
		if change.Stage == "" || !blockedStages[strings.ToLower(change.Stage)] {
			filtered = append(filtered, change)
		}
	}
	return filtered, issues
}

func mergeIssues(groups ...[]Issue) []Issue {
	seen := make(map[string]bool)
	var result []Issue
	for _, issues := range groups {
		for _, issue := range issues {
			key := strings.ToLower(issue.Stage)
			if seen[key] {
				continue
			}
			seen[key] = true
			result = append(result, issue)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Stage < result[j].Stage })
	return result
}

func parse(data []byte) ([]imageRef, []Issue, bool) {
	if data == nil {
		return nil, nil, true
	}

	lines, scanned := logicalLines(data)
	var stages []imageRef
	var issues []Issue
	if !scanned {
		issues = append(issues, Issue{})
	}
	aliases := make(map[string]bool)
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.EqualFold(fields[0], "FROM") {
			continue
		}
		ref, ok := parseFrom(fields[1:], aliases)
		if !ok {
			issues = append(issues, Issue{Stage: ref.stage})
			if ref.named {
				aliases[strings.ToLower(ref.stage)] = true
			}
			stages = append(stages, ref)
			continue
		}
		if ref.named {
			key := strings.ToLower(ref.stage)
			if aliases[key] {
				issues = append(issues, Issue{Stage: ref.stage})
				continue
			}
			aliases[key] = true
		}
		if ref.image != "" {
			stages = append(stages, ref)
		}
	}
	return stages, issues, scanned
}

func logicalLines(data []byte) ([]string, bool) {
	scanner := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF")))
	scanner.Buffer(make([]byte, 4096), 4<<20)
	var result []string
	var current strings.Builder
	var heredocs []heredocEnd
	var continued bool
	for scanner.Scan() {
		raw := scanner.Text()
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if len(heredocs) > 0 && current.Len() == 0 {
			end := heredocs[0]
			terminator := raw
			if end.stripTab {
				terminator = strings.TrimLeft(terminator, "\t")
			}
			if terminator == end.word {
				heredocs = heredocs[1:]
			}
			continue
		}
		if current.Len() > 0 {
			current.WriteByte(' ')
		}
		continued = strings.HasSuffix(line, "\\")
		if continued {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\\"))
		}
		current.WriteString(line)
		if continued {
			continue
		}
		logical := current.String()
		result = append(result, logical)
		heredocs = heredocTerminators(logical)
		current.Reset()
	}
	return result, !continued && scanner.Err() == nil && len(heredocs) == 0
}

func heredocTerminators(line string) []heredocEnd {
	fields := strings.Fields(line)
	if len(fields) == 0 || !(strings.EqualFold(fields[0], "RUN") || strings.EqualFold(fields[0], "COPY") || strings.EqualFold(fields[0], "ADD")) {
		return nil
	}
	var ends []heredocEnd
	quote := byte(0)
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
			continue
		}
		if ch != '<' || i+1 >= len(line) || line[i+1] != '<' {
			continue
		}
		i += 2
		stripTab := false
		if i < len(line) && line[i] == '-' {
			stripTab = true
			i++
		}
		if i < len(line) && (line[i] == '\'' || line[i] == '"') {
			quote = line[i]
			i++
		}
		start := i
		for i < len(line) && line[i] != quote && line[i] != ' ' && line[i] != '\t' && line[i] != ';' {
			i++
		}
		word := line[start:i]
		if word != "" {
			ends = append(ends, heredocEnd{word: word, stripTab: stripTab})
		}
		if quote != 0 && i < len(line) && line[i] == quote {
			quote = 0
		}
	}
	return ends
}

func parseFrom(fields []string, aliases map[string]bool) (imageRef, bool) {
	ref := imageRef{}
	index := 0
	for index < len(fields) && strings.HasPrefix(fields[index], "--") {
		option := fields[index]
		if option == "--platform" {
			index++
			if index == len(fields) {
				return ref, false
			}
		} else if !strings.HasPrefix(option, "--platform=") || len(strings.TrimPrefix(option, "--platform=")) == 0 {
			return ref, false
		}
		index++
	}
	if index >= len(fields) {
		return ref, false
	}
	image := fields[index]
	index++
	if index < len(fields) {
		if index+1 >= len(fields) || !strings.EqualFold(fields[index], "AS") || strings.HasPrefix(fields[index+1], "#") {
			return ref, false
		}
		ref.stage = fields[index+1]
		ref.named = true
		index += 2
	}
	if strings.Contains(image, "$") || strings.HasPrefix(image, "-") {
		return ref, false
	}
	if index < len(fields) && !strings.HasPrefix(fields[index], "#") {
		return ref, false
	}
	if strings.EqualFold(image, "scratch") || aliases[strings.ToLower(image)] {
		return ref, true
	}
	ref.image = image
	ref.repo = repository(image)
	if ref.repo == "" {
		ref.image = ""
		return ref, false
	}
	return ref, true
}

var (
	imageTag    = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	imageDigest = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:[+._-][A-Za-z][A-Za-z0-9]*)*:[a-fA-F0-9]{32,}$`)
)

func repository(image string) string {
	base, digest, hasDigest := strings.Cut(image, "@")
	if hasDigest {
		if !imageDigest.MatchString(digest) {
			return ""
		}
		algorithm, encoded, _ := strings.Cut(digest, ":")
		if size := map[string]int{"sha256": 64, "sha384": 96, "sha512": 128}[algorithm]; size != 0 && len(encoded) != size {
			return ""
		}
	}
	// Only a colon after the last slash can introduce a tag.
	lastSlash := strings.LastIndexByte(base, '/')
	if colon := strings.LastIndexByte(base, ':'); colon > lastSlash {
		if !imageTag.MatchString(base[colon+1:]) {
			return ""
		}
		base = base[:colon]
	}
	if base == "" || strings.HasPrefix(base, "/") || strings.HasSuffix(base, "/") || strings.Contains(base, "//") || strings.Contains(base[lastSlash+1:], ":") {
		return ""
	}
	return base
}

func match(left, right []imageRef) []Change {
	usedLeft := make([]bool, len(left))
	usedRight := make([]bool, len(right))
	var changes []Change

	rightNamed := make(map[string]int)
	for j, after := range right {
		if after.named {
			rightNamed[strings.ToLower(after.stage)] = j
		}
	}
	for i, before := range left {
		if !before.named {
			continue
		}
		if j, ok := rightNamed[strings.ToLower(before.stage)]; ok {
			after := right[j]
			usedLeft[i], usedRight[j] = true, true
			if before.image != "" && after.image != "" && before.image != after.image {
				changes = append(changes, Change{Stage: after.stage, Before: before.image, After: after.image})
			}
		}
	}

	identicalAfter := make(map[string][]int)
	for j, after := range right {
		if !usedRight[j] && !after.named && after.image != "" {
			identicalAfter[after.image] = append(identicalAfter[after.image], j)
		}
	}
	for i, before := range left {
		if usedLeft[i] || before.named || before.image == "" {
			continue
		}
		matches := identicalAfter[before.image]
		if len(matches) > 0 {
			j := matches[len(matches)-1]
			identicalAfter[before.image] = matches[:len(matches)-1]
			usedLeft[i], usedRight[j] = true, true
		}
	}

	leftByRepo := make(map[string][]int)
	rightByRepo := make(map[string][]int)
	for i, ref := range left {
		if !usedLeft[i] && !ref.named && ref.image != "" {
			leftByRepo[ref.repo] = append(leftByRepo[ref.repo], i)
		}
	}
	for j, ref := range right {
		if !usedRight[j] && !ref.named && ref.image != "" {
			rightByRepo[ref.repo] = append(rightByRepo[ref.repo], j)
		}
	}
	// An unresolved FROM may be another occurrence of any unnamed image.
	unknown := func(ref imageRef) bool { return !ref.named && ref.image == "" }
	leftUnknown, rightUnknown := slices.ContainsFunc(left, unknown), slices.ContainsFunc(right, unknown)
	for repo, oldIndexes := range leftByRepo {
		newIndexes := rightByRepo[repo]
		if (leftUnknown || rightUnknown) && len(newIndexes) > 0 {
			for _, i := range oldIndexes {
				usedLeft[i] = true
			}
			for _, j := range newIndexes {
				usedRight[j] = true
			}
			continue
		}
		if len(oldIndexes) == 1 && len(newIndexes) == 1 {
			i, j := oldIndexes[0], newIndexes[0]
			usedLeft[i], usedRight[j] = true, true
			changes = append(changes, Change{Before: left[i].image, After: right[j].image})
		}
	}
	for i, ref := range left {
		if !usedLeft[i] && ref.image != "" && (ref.named || !rightUnknown) {
			changes = append(changes, Change{Stage: ref.stage, Before: ref.image})
		}
	}
	for j, ref := range right {
		if !usedRight[j] && ref.image != "" && (ref.named || !leftUnknown) {
			changes = append(changes, Change{Stage: ref.stage, After: ref.image})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		a, b := changes[i], changes[j]
		if a.Stage != b.Stage {
			return a.Stage < b.Stage
		}
		if a.Before != b.Before {
			return a.Before < b.Before
		}
		return a.After < b.After
	})
	return changes
}
