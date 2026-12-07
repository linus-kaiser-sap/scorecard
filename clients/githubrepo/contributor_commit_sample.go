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

	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
	sce "github.com/ossf/scorecard/v5/errors"
)

// ListContributorCommits returns the configured commit-depth sample, requesting
// only Git author emails and revisions rather than PR and review details.
func (client *Client) ListContributorCommits() ([]clients.Commit, error) {
	return client.listContributorCommits(client.repourl.commitExpression())
}

func (client *contributorCountsClient) ListContributorCommits() ([]clients.Commit, error) {
	expression := client.ref
	if expression == "" {
		expression = client.repourl.commitExpression()
	}
	return client.listContributorCommits(expression)
}

func (client *Client) listContributorCommits(expression string) ([]clients.Commit, error) {
	var query struct {
		Repository struct {
			Object struct {
				Commit struct {
					History struct {
						Nodes []struct {
							Oid    githubv4.GitObjectID
							Author struct{ Email githubv4.String }
						}
						PageInfo struct {
							EndCursor   githubv4.String
							HasNextPage bool
						}
					} `graphql:"history(first: $samplePageSize, after: $sampleCursor)"`
				} `graphql:"... on Commit"`
			} `graphql:"object(expression: $sampleRevision)"`
		} `graphql:"repository(owner: $sampleOwner, name: $sampleRepo)"`
	}
	depth := client.commitDepth
	if depth <= 0 {
		depth = clients.DefaultCommitDepth
	}
	vars := map[string]interface{}{
		"sampleOwner":    githubv4.String(client.repourl.owner),
		"sampleRepo":     githubv4.String(client.repourl.repo),
		"sampleRevision": githubv4.String(expression),
		"sampleCursor":   (*githubv4.String)(nil),
	}
	var commits []clients.Commit
	var cursor githubv4.String
	for len(commits) < depth {
		vars["samplePageSize"] = githubv4.Int(min(defaultPageLimit, depth-len(commits)))
		if err := client.graphClient.client.Query(client.ctx, &query, vars); err != nil {
			return nil, fmt.Errorf("querying commit author sample: %w", err)
		}
		history := &query.Repository.Object.Commit.History
		remaining := depth - len(commits)
		for _, commit := range history.Nodes[:min(len(history.Nodes), remaining)] {
			commits = append(commits, clients.Commit{
				SHA: string(commit.Oid), Author: clients.User{Login: string(commit.Author.Email)},
			})
		}
		if len(history.Nodes) == 0 && history.PageInfo.HasNextPage {
			return nil, sce.WithMessage(sce.ErrScorecardInternal, "empty commit sample page before end of history")
		}
		if !history.PageInfo.HasNextPage || len(commits) >= depth {
			return commits, nil
		}
		if history.PageInfo.EndCursor == "" || history.PageInfo.EndCursor == cursor {
			return nil, sce.WithMessage(sce.ErrScorecardInternal, "invalid commit sample pagination")
		}
		cursor = history.PageInfo.EndCursor
		vars["sampleCursor"] = cursor
	}
	return commits, nil
}
