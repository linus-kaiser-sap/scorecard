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
)

// ContributorAbsFac counts sampled commits by their Git author email.
func ContributorAbsFac(c *checker.CheckRequest) (checker.ContributorAbsFacData, error) {
    var commits []clients.Commit
    var err error
    if sampler, supported := c.RepoClient.(clients.ContributorCommitSampler); supported {
        commits, err = sampler.ListContributorCommits()
    } else {
        commits, err = c.RepoClient.ListCommits()
    }
    if err != nil {
        return checker.ContributorAbsFacData{}, fmt.Errorf("sampling Git author emails: %w", err)
    }
    result := checker.ContributorAbsFacData{
        DefaultBranchCommits: commits,
        AuthorCommitCounts: make(map[string]int),
        UsesCommitSample: true,
    }
    for i := range commits {
        email := commits[i].Author.Login
        if email == "" {
            result.UnattributedCommits++
        } else {
            result.AuthorCommitCounts[email]++
        }
    }
    return result, nil
}
