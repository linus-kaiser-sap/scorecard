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
	"fmt"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

// ContributorAbsFac collects historical contribution counts from the hosting API.
func ContributorAbsFac(c *checker.CheckRequest) (checker.ContributorAbsFacData, error) {
	counter, supported := c.RepoClient.(clients.ContributorCommitCounter)
	if !supported {
		err := fmt.Errorf("historical contributor counts: %w", clients.ErrUnsupportedFeature)
		return checker.ContributorAbsFacData{}, err
	}
	summary, err := counter.GetContributorCommitSummary()
	if err != nil {
		return checker.ContributorAbsFacData{}, fmt.Errorf("collecting contributor counts: %w", err)
	}
	if summary.TotalCommits < 0 {
		return checker.ContributorAbsFacData{}, sce.WithMessage(sce.ErrScorecardInternal, "negative total commit count")
	}
	counts := summary.Contributors
	remaining := summary.TotalCommits
	for _, contributor := range counts {
		if contributor.Commits < 0 {
			err := sce.WithMessage(sce.ErrScorecardInternal, "negative contributor commit count")
			return checker.ContributorAbsFacData{}, err
		}
		if contributor.Commits > remaining {
			err := sce.WithMessage(sce.ErrScorecardInternal, "contributor counts exceed total commits")
			return checker.ContributorAbsFacData{}, err
		}
		remaining -= contributor.Commits
	}
	result := checker.ContributorAbsFacData{
		ContributorCommitCounts: counts,
		AuthorCommitCounts:      make(map[string]int),
		TotalCommits:            &summary.TotalCommits,
		Truncated:               summary.Truncated,
	}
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
