// Copyright 2023 OpenSSF Scorecard Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package githubrepo

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
)

type badGatewayRoundTripper struct {
	requestCounter *int
}

func TestCommitsFromAuthorAttribution(t *testing.T) {
	t.Parallel()
	var data graphqlData
	history := &data.Repository.Object.Commit.History
	// Grow the slices without repeating their anonymous GraphQL node types.
	history.Nodes = slices.Grow(history.Nodes, 4)[:4]
	nodes := history.Nodes
	merger, githubName := "merger", "GitHub"
	nodes[0].Oid = "direct"
	nodes[0].Author.User.Login = "alice"
	nodes[0].Committer.User.Login = &merger
	nodes[1].Oid = "squash"
	nodes[1].Author.User.Login = "bob"
	nodes[1].Committer.Name = &githubName
	nodes[1].Signature.IsValid = true
	nodes[1].Signature.WasSignedByGitHub = true
	nodes[2].Oid = "bot"
	nodes[2].Author.User.Login = "dependabot[bot]"
	nodes[2].Committer.User.Login = &merger
	nodes[3].Oid = "unknown"
	nodes[3].Committer.User.Login = &merger
	prs := &nodes[3].AssociatedPullRequests
	prs.Nodes = slices.Grow(prs.Nodes, 1)[:1]
	prs.Nodes[0].Author.Login = "pr-author"
	prs.Nodes[0].Repository.Name = "repo"
	prs.Nodes[0].Repository.Owner.Login = "owner"
	got, err := commitsFrom(&data, "owner", "repo")
	if err != nil {
		t.Fatal(err)
	}
	want := []clients.Commit{
		{SHA: "direct", Author: clients.User{Login: "alice"}, Committer: clients.User{Login: "merger"}},
		{SHA: "squash", Author: clients.User{Login: "bob"}, Committer: clients.User{Login: "github"}},
		{SHA: "bot", Author: clients.User{Login: "dependabot[bot]"}, Committer: clients.User{Login: "merger"}},
		{SHA: "unknown", Committer: clients.User{Login: "merger"}, AssociatedMergeRequest: clients.PullRequest{
			Author: clients.User{Login: "pr-author"},
		}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("commits mismatch (-want +got):\n%s", diff)
	}
}

func (b badGatewayRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	*b.requestCounter += 1
	return &http.Response{
		StatusCode: http.StatusBadGateway,
		Status:     "502 Bad Gateway",
	}, nil
}

func Test_getCommits_retry(t *testing.T) {
	t.Parallel()
	var nRequests int
	rt := badGatewayRoundTripper{requestCounter: &nRequests}
	handler := graphqlHandler{
		client: githubv4.NewClient(&http.Client{
			Transport: rt,
		}),
	}
	handler.init(t.Context(), &Repo{}, 1)
	_, err := handler.getCommits()
	if err == nil {
		t.Error("expected error")
	}
	want := retryLimit + 1 // 1 represents the initial request
	if *rt.requestCounter != want {
		t.Errorf("wanted %d retries, got %d", want, *rt.requestCounter)
	}
}
