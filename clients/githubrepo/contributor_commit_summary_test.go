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
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-github/v82/github"
	"github.com/shurcooL/githubv4"

	"github.com/ossf/scorecard/v5/clients"
)

func TestGetContributorCommitSummary(t *testing.T) {
	t.Parallel()
	for _, failCount := range []bool{false, true} {
		t.Run(fmt.Sprintf("count-query-failure=%t", failCount), func(t *testing.T) {
			t.Parallel()
			rt, requests := contributorSummaryTransport(t, failCount)
			httpClient := &http.Client{Transport: rt}
			client := &Client{
				ctx: t.Context(), repourl: &Repo{owner: "owner", repo: "repo", commitSHA: clients.HeadSHA},
				repoClient: github.NewClient(httpClient), graphClient: &graphqlHandler{client: githubv4.NewClient(httpClient)},
			}
			got, err := client.GetContributorCommitSummary()
			if failCount {
				if err == nil || len(got.Contributors) != 0 {
					t.Errorf("got partial summary after count failure: %+v, %v", got, err)
				}
			} else if err != nil || got.TotalCommits != 1000 || !got.Truncated || len(got.Contributors) != 1 {
				t.Errorf("unexpected summary: %+v, %v", got, err)
			}
			if *requests != 2 {
				t.Errorf("got %d requests, want one contributor page and one count query", *requests)
			}
		})
	}
}

func contributorSummaryTransport(t *testing.T, failCount bool) (historyRoundTripper, *int) {
	t.Helper()
	requests := 0
	rt := historyRoundTripper(func(r *http.Request) (*http.Response, error) {
		requests++
		response := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header)}
		switch r.URL.Path {
		case "/repos/owner/repo/contributors":
			response.Body = io.NopCloser(strings.NewReader(`[{"login":"alice","contributions":50}]`))
			response.Header.Set("Link", `<https://api.github.com/repos/owner/repo/contributors?page=2>; rel="next"`)
		case "/graphql":
			request, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, fmt.Errorf("read count query: %w", err)
			}
			if !strings.Contains(string(request), "defaultBranchRef") ||
				!strings.Contains(string(request), "history{totalCount}") || strings.Contains(string(request), "nodes") {
				t.Errorf("unexpected count query: %s", request)
			}
			response.Body = io.NopCloser(strings.NewReader(`{"data":{"repository":{"defaultBranchRef":{"target":{"history":{"totalCount":1000}}}}}}`))
			if failCount {
				response.StatusCode = http.StatusInternalServerError
			}
		default:
			t.Errorf("unexpected request: %s", r.URL)
			response.Body = io.NopCloser(strings.NewReader(`{}`))
		}
		return response, nil
	})
	return rt, &requests
}
