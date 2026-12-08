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

package utests

import "github.com/ossf/scorecard/v5/clients"

// ContributorCommitCounter supplies historical counts without individual commit lookups.
type ContributorCommitCounter struct {
	clients.RepoClient
	Err          error
	TotalCommits *int
	Counts       []clients.ContributorCommitCount
	Truncated    bool
}

func (c *ContributorCommitCounter) ListContributorCommitCounts() ([]clients.ContributorCommitCount, error) {
	return c.Counts, c.Err
}

func (c *ContributorCommitCounter) GetContributorCommitSummary() (clients.ContributorCommitSummary, error) {
	total := 0
	if c.TotalCommits != nil {
		total = *c.TotalCommits
	} else {
		for _, contributor := range c.Counts {
			total += contributor.Commits
		}
	}
	return clients.ContributorCommitSummary{Contributors: c.Counts, TotalCommits: total, Truncated: c.Truncated}, c.Err
}
