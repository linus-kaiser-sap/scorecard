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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
)

type badGatewayRoundTripper struct {
	requestCounter *int
}

type historyRoundTripper func(*http.Request) (*http.Response, error)

func (rt historyRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return rt(r)
}

func newHistoryRoundTripper(t *testing.T, available int, requests, offset *int) historyRoundTripper {
	t.Helper()
	return historyRoundTripper(func(r *http.Request) (*http.Response, error) {
		var request struct {
			Query     string `json:"query"`
			Variables struct {
				HistoryCursor    *string `json:"historyCursor"`
				CommitsToAnalyze int     `json:"commitsToAnalyze"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			return nil, fmt.Errorf("decode request: %w", err)
		}
		if !strings.Contains(request.Query, "author{email}") {
			t.Errorf("query does not request Git author email: %s", request.Query)
		}
		if got, want := request.Variables.CommitsToAnalyze, min(100, clients.DefaultCommitDepth-*offset); got != want {
			t.Errorf("page size = %d, want %d", got, want)
		}
		if *offset == 0 {
			if request.Variables.HistoryCursor != nil {
				t.Error("first request has a cursor")
			}
		} else if request.Variables.HistoryCursor == nil || *request.Variables.HistoryCursor != strconv.Itoa(*offset) {
			t.Errorf("cursor does not match offset %d", *offset)
		}
		count := min(request.Variables.CommitsToAnalyze, available-*offset)
		nodes := make([]string, count)
		for i := range nodes {
			// Git author email is available without a linked GitHub user.
			nodes[i] = fmt.Sprintf(`{"oid":"commit-%d","author":{"email":"alice@example.com"}}`, *offset+i)
		}
		*offset += count
		*requests++
		body := fmt.Sprintf(
			`{"data":{"repository":{"object":{"history":{"nodes":[%s],"pageInfo":{"endCursor":"%d","hasNextPage":%t}}}}}}`,
			strings.Join(nodes, ","), *offset, *offset < available)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
}

func TestGetCommitsHistoryWindow(t *testing.T) {
	t.Parallel()
	for _, available := range []int{0, 2, 101, 1000, 1005} {
		t.Run(strconv.Itoa(available), func(t *testing.T) {
			t.Parallel()
			requests, offset := 0, 0
			rt := newHistoryRoundTripper(t, available, &requests, &offset)
			handler := graphqlHandler{client: githubv4.NewClient(&http.Client{Transport: rt})}
			handler.init(t.Context(), &Repo{}, clients.DefaultCommitDepth)
			commits, err := handler.getCommits()
			if err != nil {
				t.Fatal(err)
			}
			want := min(available, clients.DefaultCommitDepth)
			if len(commits) != want {
				t.Fatalf("got %d commits, want %d", len(commits), want)
			}
			for i := range commits {
				if commits[i].SHA != fmt.Sprintf("commit-%d", i) || commits[i].Author.Login != "alice@example.com" {
					t.Errorf("unexpected commit at index %d: %+v", i, commits[i])
				}
			}
			if _, err := handler.getCommits(); err != nil {
				t.Fatal(err)
			}
			if expected := max(1, (want+99)/100); requests != expected {
				t.Errorf("got %d requests including cached read, want %d", requests, expected)
			}
		})
	}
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
	nodes[0].Author.Email = "alice@example.com"
	nodes[0].Committer.User.Login = &merger
	nodes[1].Oid = "squash"
	nodes[1].Author.Email = "bob@example.com"
	nodes[1].Committer.Name = &githubName
	nodes[1].Signature.IsValid = true
	nodes[1].Signature.WasSignedByGitHub = true
	nodes[2].Oid = "bot"
	nodes[2].Author.Email = "49699333+dependabot[bot]@users.noreply.github.com"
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
		{SHA: "direct", Author: clients.User{Login: "alice@example.com"}, Committer: clients.User{Login: "merger"}},
		{SHA: "squash", Author: clients.User{Login: "bob@example.com"}, Committer: clients.User{Login: "github"}},
		{
			SHA:       "bot",
			Author:    clients.User{Login: "49699333+dependabot[bot]@users.noreply.github.com"},
			Committer: clients.User{Login: "merger"},
		},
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
