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
)

// ContributorAbsFac collects commit author attribution for Contributor-Absence-Factor.
func ContributorAbsFac(c *checker.CheckRequest) (checker.ContributorAbsFacData, error) {
	var result checker.ContributorAbsFacData

	// ListCommits returns the history sample configured by the client's commit depth.
	commits, err := c.RepoClient.ListCommits()
	if err != nil {
		return result, fmt.Errorf("listing commits: %w", err)
	}
	result.DefaultBranchCommits = commits
	result.AuthorCommitCounts = make(map[string]int)
	for i := range commits {
		author := &commits[i].Author
		if author.Login == "" {
			// A committer or PR author cannot substitute for a missing commit author.
			result.UnattributedCommits++
		} else {
			result.AuthorCommitCounts[author.Login]++
		}
	}

	return result, nil
}
