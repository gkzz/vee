package githubrepo

import (
	"errors"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, name := range []string{"Example-Org/Go.Lib_v2", "managed_user/.github", "a/" + strings.Repeat("b", 100)} {
		t.Run(name, func(t *testing.T) {
			repo, err := Parse(name)
			owner, repository, _ := strings.Cut(name, "/")
			if err != nil || repo.Owner != owner || repo.Name != repository || repo.FullName() != name {
				t.Fatalf("Parse(%q) = %#v, %v", name, repo, err)
			}
		})
	}
}

func TestParseRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{
		"", "a", "/b", "a/", "a/b/c", "a//b", "a/.", "a/..", "./b",
		"a/%2e%2e", "a/b%2fc", "a/b?x", "a/b#x", "a/b\\c", "a/b\n",
		"https://github.com/a/b", "a/é", " a/b", "a/b ", "a/" + strings.Repeat("b", 101),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(name); !errors.Is(err, ErrInvalidRepository) {
				t.Fatalf("Parse(%q) error = %v", name, err)
			}
		})
	}
}
