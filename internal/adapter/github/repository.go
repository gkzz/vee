package github

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gkzz/vee/internal/githubrepo"
)

type Repository struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	Visibility    string `json:"visibility"`
	Private       bool   `json:"private"`
	Archived      bool   `json:"archived"`
	Disabled      bool   `json:"disabled"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
}

// GetRepository returns metadata only when GitHub reports a matching public
// repository. The caller must authorize the lookup before calling this method.
func (c *Client) GetRepository(ctx context.Context, repo githubrepo.Repository) (Repository, error) {
	if !repo.Valid() {
		return Repository{}, githubrepo.ErrInvalidRepository
	}
	name := repo.FullName()
	body, err := c.get(ctx, "/repos/"+name)
	if err != nil {
		return Repository{}, err
	}
	var response *struct {
		ID            int64  `json:"id"`
		FullName      string `json:"full_name"`
		Visibility    string `json:"visibility"`
		Private       *bool  `json:"private"`
		Archived      *bool  `json:"archived"`
		Disabled      *bool  `json:"disabled"`
		DefaultBranch string `json:"default_branch"`
		HTMLURL       string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response == nil {
		return Repository{}, ErrInvalidResponse
	}
	if response.Visibility != "public" || response.Private == nil || *response.Private {
		return Repository{}, ErrNotPublic
	}
	result := Repository{
		ID: response.ID, FullName: response.FullName, Visibility: response.Visibility,
		DefaultBranch: response.DefaultBranch, HTMLURL: response.HTMLURL,
	}
	if _, err := githubrepo.Parse(result.FullName); err != nil ||
		!strings.EqualFold(name, result.FullName) || result.ID <= 0 ||
		response.Archived == nil || response.Disabled == nil ||
		!strings.EqualFold(result.HTMLURL, "https://github.com/"+result.FullName) {
		return Repository{}, ErrInvalidResponse
	}
	result.Archived = *response.Archived
	result.Disabled = *response.Disabled
	return result, nil
}
