// Copyright 2022 OpenSSF Scorecard Authors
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

package raw

import (
	"errors"
	"fmt"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

// ContributorAbsFac collects historical counts for Contributor-Absence-Factor.
func ContributorAbsFac(c *checker.CheckRequest) (checker.ContributorAbsFacData, error) {
	var result checker.ContributorAbsFacData

	counter, supported := c.RepoClient.(clients.ContributorCommitCounter)
	if !supported {
		return result, fmt.Errorf("historical contributor counts: %w", clients.ErrUnsupportedFeature)
	}
	counts, err := counter.ListContributorCommitCounts()
	var sampledCommits []clients.Commit
	if errors.Is(err, clients.ErrContributorCountsTooLarge) {
		counts, sampledCommits, err = contributorCommitSample(c.RepoClient)
		result.UsesCommitSample = true
	}
	if err != nil {
		return checker.ContributorAbsFacData{}, fmt.Errorf("collecting contributor counts: %w", err)
	}
	for _, contributor := range counts {
		if contributor.Commits < 0 {
			return result, sce.WithMessage(sce.ErrScorecardInternal, "negative contributor commit count")
		}
	}
	result.ContributorCommitCounts = counts
	result.DefaultBranchCommits = sampledCommits
	result.AuthorCommitCounts = make(map[string]int)
	for _, contributor := range counts {
		if contributor.Commits == 0 {
			continue
		}
		identity := contributor.Login
		if identity == "" {
			identity = contributor.Email
		}
		if identity == "" {
			result.UnattributedCommits += contributor.Commits
		} else {
			result.AuthorCommitCounts[identity] += contributor.Commits
		}
	}

	return result, nil
}

func contributorCommitSample(repo clients.RepoClient) ([]clients.ContributorCommitCount, []clients.Commit, error) {
	sampler, supported := repo.(clients.ContributorCommitSampler)
	if !supported {
		return nil, nil, fmt.Errorf("commit sample fallback: %w", clients.ErrUnsupportedFeature)
	}
	commits, err := sampler.ListContributorCommits()
	if err != nil {
		return nil, nil, fmt.Errorf("sampling commit authors after contributor API size limit: %w", err)
	}
	counts := make([]clients.ContributorCommitCount, 0, len(commits))
	for i := range commits {
		counts = append(counts, clients.ContributorCommitCount{Email: commits[i].Author.Login, Commits: 1})
	}
	return counts, commits, nil
}
