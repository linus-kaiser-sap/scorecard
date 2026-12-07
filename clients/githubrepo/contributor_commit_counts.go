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
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/go-github/v82/github"

	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

// ListContributorCommitCounts returns GitHub's cached historical contribution counts.
// It includes unlinked authors and excludes the CODEOWNERS and profile enrichment
// performed by ListContributors. GitHub does not expose counts for a selected commit.
func (client *Client) ListContributorCommitCounts() ([]clients.ContributorCommitCount, error) {
	if !strings.EqualFold(client.repourl.commitSHA, clients.HeadSHA) {
		return nil, fmt.Errorf("ListContributorCommitCounts requires HEAD: %w", clients.ErrUnsupportedFeature)
	}
	opts := &github.ListContributorsOptions{
		Anon:        "1",
		ListOptions: github.ListOptions{PerPage: defaultPageLimit, Page: 1},
	}
	var counts []clients.ContributorCommitCount
	for {
		contributors, response, err := client.repoClient.Repositories.ListContributors(
			client.ctx, client.repourl.owner, client.repourl.repo, opts)
		if err != nil {
			var apiError *github.ErrorResponse
			if errors.As(err, &apiError) && apiError.Response != nil && apiError.Response.StatusCode == http.StatusForbidden &&
				strings.Contains(strings.ToLower(apiError.Message), "history or contributor list is too large") {
				return nil, fmt.Errorf("%w: %w", clients.ErrContributorCountsTooLarge, err)
			}
			return nil, fmt.Errorf("GitHub contributors API: %w", err)
		}
		if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
			return nil, sce.WithMessage(sce.ErrScorecardInternal, "unexpected contributor counts response")
		}
		for _, contributor := range contributors {
			if contributor.GetContributions() < 0 {
				return nil, sce.WithMessage(sce.ErrScorecardInternal, "negative contributor commit count")
			}
			counts = append(counts, clients.ContributorCommitCount{
				Login: contributor.GetLogin(), Email: contributor.GetEmail(), Commits: contributor.GetContributions(),
			})
		}
		if response.NextPage == 0 {
			return counts, nil
		}
		if response.NextPage <= opts.Page {
			return nil, sce.WithMessage(sce.ErrScorecardInternal, "invalid contributor counts pagination")
		}
		opts.Page = response.NextPage
	}
}
