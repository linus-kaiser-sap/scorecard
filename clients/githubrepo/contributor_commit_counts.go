// Copyright 2026 OpenSSF Scorecard Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package githubrepo

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-github/v82/github"
	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

const contributorCountLimit = 5

// ListContributorCommitCounts returns the five leading cached contribution counts.
// It includes unlinked authors and excludes the CODEOWNERS and profile enrichment
// performed by ListContributors. GitHub does not expose counts for a selected commit.
func (client *Client) ListContributorCommitCounts() ([]clients.ContributorCommitCount, error) {
	counts, _, err := client.listContributorCommitCounts()
	return counts, err
}

func (client *Client) listContributorCommitCounts() ([]clients.ContributorCommitCount, bool, error) {
	if !strings.EqualFold(client.repourl.commitSHA, clients.HeadSHA) {
		return nil, false, fmt.Errorf("ListContributorCommitCounts requires HEAD: %w", clients.ErrUnsupportedFeature)
	}
	opts := &github.ListContributorsOptions{
		Anon:        "1",
		ListOptions: github.ListOptions{PerPage: contributorCountLimit, Page: 1},
	}
	var counts []clients.ContributorCommitCount
	contributors, response, err := client.repoClient.Repositories.ListContributors(
		client.ctx, client.repourl.owner, client.repourl.repo, opts)
	if err != nil {
		return nil, false, fmt.Errorf("GitHub contributors API: %w", err)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
		return nil, false, sce.WithMessage(sce.ErrScorecardInternal, "unexpected contributor counts response")
	}
	if len(contributors) > contributorCountLimit {
		return nil, false, sce.WithMessage(sce.ErrScorecardInternal, "too many contributors in first page")
	}
	if response.NextPage != 0 && response.NextPage <= opts.Page {
		return nil, false, sce.WithMessage(sce.ErrScorecardInternal, "invalid contributor counts pagination")
	}
	for _, contributor := range contributors {
		if contributor.GetContributions() < 0 {
			return nil, false, sce.WithMessage(sce.ErrScorecardInternal, "negative contributor commit count")
		}
		counts = append(counts, clients.ContributorCommitCount{
			Login: contributor.GetLogin(), Email: contributor.GetEmail(), Commits: contributor.GetContributions(),
		})
	}
	return counts, response.NextPage != 0, nil
}

// GetContributorCommitSummary uses one contributors page and a count-only GraphQL query.
func (client *Client) GetContributorCommitSummary() (clients.ContributorCommitSummary, error) {
	counts, truncated, err := client.listContributorCommitCounts()
	if err != nil {
		return clients.ContributorCommitSummary{}, err
	}
	var query struct {
		Repository struct {
			DefaultBranchRef *struct {
				Target struct {
					Commit struct {
						History struct{ TotalCount githubv4.Int }
					} `graphql:"... on Commit"`
				}
			}
		} `graphql:"repository(owner: $countOwner, name: $countRepo)"`
	}
	vars := map[string]interface{}{
		"countOwner": githubv4.String(client.repourl.owner),
		"countRepo":  githubv4.String(client.repourl.repo),
	}
	if err := client.graphClient.client.Query(client.ctx, &query, vars); err != nil {
		return clients.ContributorCommitSummary{}, fmt.Errorf("querying default branch commit count: %w", err)
	}
	total := 0
	if ref := query.Repository.DefaultBranchRef; ref != nil {
		total = int(ref.Target.Commit.History.TotalCount)
	}
	return clients.ContributorCommitSummary{Contributors: counts, TotalCommits: total, Truncated: truncated}, nil
}
