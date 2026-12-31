package custommanager

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrMatchLimit = errors.New("match limit exceeded")
	ErrCapture    = errors.New("empty or unmatched version capture")
)

const matchLimit = 10000

func compileMatchPattern(raw string) (*regexp.Regexp, error) {
	pattern, err := regexp.Compile(raw)
	if err != nil {
		return nil, fmt.Errorf("is not a valid Go regular expression")
	}
	count := 0
	for _, name := range pattern.SubexpNames() {
		if name == "version" {
			count++
		}
	}
	if count != 1 {
		return nil, fmt.Errorf("must have exactly one named version group")
	}
	return pattern, nil
}

// Extract counts full matches before examining captures. Never return a
// truncated distribution. A missing capture leaves other observations intact.
func (m Manager) Extract(content string) (map[string]int, error) {
	return m.ExtractWithPositions(content, nil)
}

// ExtractWithPositions also reports the half-open byte range of each valid
// version capture. No positions are reported if the match limit is exceeded.
func (m Manager) ExtractWithPositions(content string, visit func(start, end int)) (map[string]int, error) {
	matches := m.pattern.FindAllStringSubmatchIndex(content, matchLimit+1)
	if len(matches) > matchLimit {
		return nil, ErrMatchLimit
	}
	counts := make(map[string]int)
	var gap error
	for _, loc := range matches {
		start, end := loc[2*m.version], loc[2*m.version+1]
		if start < 0 || start == end {
			gap = ErrCapture
			continue
		}
		if visit != nil {
			visit(start, end)
		}
		counts[strings.Clone(content[start:end])]++
	}
	return counts, gap
}
