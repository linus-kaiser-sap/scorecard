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
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-github/v82/github"

	"github.com/ossf/scorecard/v5/clients"
)

func TestListContributorCommitCounts(t *testing.T) {
	t.Parallel()
	requests := 0
	rt := historyRoundTripper(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Path != "/repos/owner/repo/contributors" || r.URL.Query().Get("anon") != "1" ||
			r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("page") != strconv.Itoa(requests) {
			t.Errorf("unexpected request: %s", r.URL)
		}
		response := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header)}
		switch requests {
		case 1:
			response.Body = io.NopCloser(strings.NewReader(`[{"login":"alice","contributions":500}]`))
			response.Header.Set("Link", `<https://api.github.com/repos/owner/repo/contributors?anon=1&per_page=100&page=2>; rel="next"`)
		case 2:
			response.Body = io.NopCloser(strings.NewReader(`[{"email":"unlinked@example.com","contributions":300},{"contributions":2}]`))
		default:
			t.Errorf("unexpected extra request: %s", r.URL)
			response.Body = io.NopCloser(strings.NewReader(`[]`))
		}
		return response, nil
	})
	client := &Client{
		ctx: t.Context(), repourl: &Repo{owner: "owner", repo: "repo", commitSHA: clients.HeadSHA},
		repoClient:  github.NewClient(&http.Client{Transport: rt}),
		commitDepth: 1,
	}
	got, err := client.ListContributorCommitCounts()
	if err != nil {
		t.Fatal(err)
	}
	want := []clients.ContributorCommitCount{
		{Login: "alice", Commits: 500}, {Email: "unlinked@example.com", Commits: 300}, {Commits: 2},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("counts mismatch (-want +got):\n%s", diff)
	}
	if requests != 2 {
		t.Errorf("got %d requests, want 2 with no profile lookups", requests)
	}
}

func TestListContributorCommitCountsPartialFailure(t *testing.T) {
	t.Parallel()
	requests := 0
	rt := historyRoundTripper(func(*http.Request) (*http.Response, error) {
		requests++
		response := &http.Response{
			StatusCode: http.StatusInternalServerError, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{"message":"failed"}`)),
		}
		if requests == 1 {
			response.StatusCode = http.StatusOK
			response.Body = io.NopCloser(strings.NewReader(`[{"login":"alice","contributions":500}]`))
			response.Header.Set("Link", `<https://api.github.com/repos/owner/repo/contributors?page=2>; rel="next"`)
		}
		return response, nil
	})
	client := &Client{
		ctx: t.Context(), repourl: &Repo{commitSHA: clients.HeadSHA},
		repoClient: github.NewClient(&http.Client{Transport: rt}),
	}
	got, err := client.ListContributorCommitCounts()
	if err == nil || got != nil || requests != 2 {
		t.Errorf("got %v, %v after %d requests; want no partial counts on page-two failure", got, err, requests)
	}
}

func TestListContributorCommitCountsResponses(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name         string
		body         string
		link         string
		status       int
		wantError    bool
		wantTooLarge bool
	}{
		{name: "empty repository", status: http.StatusNoContent},
		{name: "empty list", status: http.StatusOK, body: `[]`},
		{name: "negative count", status: http.StatusOK, body: `[{"contributions":-1}]`, wantError: true},
		{name: "API failure", status: http.StatusInternalServerError, body: `{"message":"failed"}`, wantError: true},
		{
			name: "repository too large", status: http.StatusForbidden, wantError: true, wantTooLarge: true,
			body: `{"message":"The history or contributor list is too large to list contributors for this repository via the API."}`,
		},
		{name: "rate limit", status: http.StatusForbidden, body: `{"message":"API rate limit exceeded"}`, wantError: true},
		{name: "permissions", status: http.StatusForbidden, body: `{"message":"Resource not accessible by integration"}`, wantError: true},
		{name: "pending data", status: http.StatusAccepted, body: `[]`, wantError: true},
		{
			name: "repeated page", status: http.StatusOK, body: `[]`, wantError: true,
			link: `<https://api.github.com/repos/owner/repo/contributors?page=1>; rel="next"`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rt := historyRoundTripper(func(*http.Request) (*http.Response, error) {
				response := &http.Response{
					StatusCode: tt.status, Header: make(http.Header),
					Body: io.NopCloser(strings.NewReader(tt.body)),
				}
				response.Header.Set("Link", tt.link)
				return response, nil
			})
			client := &Client{
				ctx: t.Context(), repourl: &Repo{commitSHA: clients.HeadSHA},
				repoClient: github.NewClient(&http.Client{Transport: rt}),
			}
			got, err := client.ListContributorCommitCounts()
			if (err != nil) != tt.wantError || len(got) != 0 {
				t.Errorf("got %v, %v; want empty results and error=%t", got, err, tt.wantError)
			}
			if errors.Is(err, clients.ErrContributorCountsTooLarge) != tt.wantTooLarge {
				t.Errorf("size-limit classification = %v, want %t", err, tt.wantTooLarge)
			}
		})
	}
}

func TestListContributorCommitCountsSelectedCommit(t *testing.T) {
	t.Parallel()
	client := &Client{repourl: &Repo{commitSHA: strings.Repeat("a", 40)}}
	if _, err := client.ListContributorCommitCounts(); !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Errorf("got %v, want unsupported selected commit without an API request", err)
	}
}
