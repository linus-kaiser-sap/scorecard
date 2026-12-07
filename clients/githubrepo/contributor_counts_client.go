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
	"io"
	"io/fs"
	"strings"

	"github.com/google/go-github/v82/github"
	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
)

// contributorCountsClient supplies only the commit metadata required by startup
// and reads annotations through the contents API, without downloading a checkout.
type contributorCountsClient struct {
	*Client
	ref string
}

// ForContributorCounts returns a client for running only the historical contributor
// check or its probe. ListCommits on this view supplies only the scanned revision.
func (client *Client) ForContributorCounts() clients.RepoClient {
	return &contributorCountsClient{Client: client}
}

func (client *contributorCountsClient) ListCommits() ([]clients.Commit, error) {
	var query struct {
		Repository struct {
			Object struct {
				Commit struct {
					Oid githubv4.GitObjectID
				} `graphql:"... on Commit"`
			} `graphql:"object(expression: $metadataRevision)"`
		} `graphql:"repository(owner: $metadataOwner, name: $metadataRepo)"`
	}
	vars := map[string]interface{}{
		"metadataOwner":    githubv4.String(client.repourl.owner),
		"metadataRepo":     githubv4.String(client.repourl.repo),
		"metadataRevision": githubv4.String(client.repourl.commitExpression()),
	}
	if err := client.graphClient.client.Query(client.ctx, &query, vars); err != nil {
		return nil, fmt.Errorf("reading repository revision: %w", err)
	}
	client.ref = string(query.Repository.Object.Commit.Oid)
	if client.ref == "" {
		return nil, nil
	}
	return []clients.Commit{{SHA: client.ref}}, nil
}

func (client *contributorCountsClient) LocalPath() (string, error) {
	return "", nil
}

func (client *contributorCountsClient) GetFileReader(filename string) (io.ReadCloser, error) {
	if !fs.ValidPath(filename) {
		return nil, fmt.Errorf("repository content path %q: %w", filename, fs.ErrInvalid)
	}
	ref := client.ref
	if ref == "" {
		ref = client.repourl.commitExpression()
	}
	file, _, _, err := client.repoClient.Repositories.GetContents(client.ctx, client.repourl.owner,
		client.repourl.repo, filename, &github.RepositoryContentGetOptions{Ref: ref})
	if err != nil {
		return nil, fmt.Errorf("reading repository content: %w", err)
	}
	if file == nil || file.GetType() != "file" {
		return nil, fmt.Errorf("repository content %q is not a file: %w", filename, fs.ErrInvalid)
	}
	content, err := file.GetContent()
	if err != nil {
		return nil, fmt.Errorf("decoding repository content: %w", err)
	}
	return io.NopCloser(strings.NewReader(content)), nil
}
