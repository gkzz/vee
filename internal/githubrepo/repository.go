// Package githubrepo validates GitHub repository identifiers.
//
// See docs/specs/internal/githubrepo/README.md for the package specification.
package githubrepo

import (
	"errors"
	"strings"
)

var ErrInvalidRepository = errors.New("invalid GitHub repository identifier")

type Repository struct {
	Owner string
	Name  string
}

func (r Repository) FullName() string {
	return r.Owner + "/" + r.Name
}

// Valid reports whether the fields form a supported owner/repo identifier.
func (r Repository) Valid() bool {
	return validPart(r.Owner, "-_") &&
		len(r.Name) <= 100 && r.Name != "." && r.Name != ".." &&
		validPart(r.Name, "-_.")
}

func Parse(value string) (Repository, error) {
	owner, name, _ := strings.Cut(value, "/")
	repo := Repository{Owner: owner, Name: name}
	if !repo.Valid() {
		return Repository{}, ErrInvalidRepository
	}
	return repo, nil
}

func validPart(value, punctuation string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || strings.ContainsRune(punctuation, c)) {
			return false
		}
	}
	return true
}
