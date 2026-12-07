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
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/shurcooL/githubv4"
)

func TestContributorCommitSample(t *testing.T) {
	t.Parallel()
	for _, available := range []int{0, 1, 101, 105} {
		t.Run(strconv.Itoa(available), func(t *testing.T) {
			t.Parallel()
			offset := 0
			rt := contributorSampleTransport(t, available, &offset)
			client := &Client{
				ctx: t.Context(), repourl: &Repo{}, commitDepth: 101,
				graphClient: &graphqlHandler{client: githubv4.NewClient(&http.Client{Transport: rt})},
			}
			got, err := client.ListContributorCommits()
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != min(available, 101) {
				t.Fatalf("got %d commits, want %d", len(got), min(available, 101))
			}
			for i := range got {
				if got[i].SHA != fmt.Sprintf("commit-%d", i) || got[i].Author.Login != "author@example.com" {
					t.Errorf("unexpected author at index %d: %+v", i, got[i])
				}
			}
		})
	}
}

func TestContributorCommitSamplePartialFailure(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, body string
		status     int
	}{
		{name: "API error", status: http.StatusInternalServerError, body: `{"message":"failed"}`},
		{
			name: "repeated cursor", status: http.StatusOK,
			body: `{"data":{"repository":{"object":{"history":{"nodes":[{"oid":"2","author":{"email":"b@example.com"}}],"pageInfo":{"endCursor":"first","hasNextPage":true}}}}}}`,
		},
		{
			name: "empty page before end", status: http.StatusOK,
			body: `{"data":{"repository":{"object":{"history":{"nodes":[],"pageInfo":{"endCursor":"second","hasNextPage":true}}}}}}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			requests := 0
			rt := historyRoundTripper(func(*http.Request) (*http.Response, error) {
				requests++
				body, status := tt.body, tt.status
				if requests == 1 {
					status = http.StatusOK
					body = `{"data":{"repository":{"object":{"history":{"nodes":[{"oid":"1","author":{"email":"a@example.com"}}],"pageInfo":{"endCursor":"first","hasNextPage":true}}}}}}`
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			client := &Client{
				ctx: t.Context(), repourl: &Repo{}, commitDepth: 3,
				graphClient: &graphqlHandler{client: githubv4.NewClient(&http.Client{Transport: rt})},
			}
			got, err := client.ListContributorCommits()
			if err == nil || got != nil || requests != 2 {
				t.Errorf("got %v, %v after %d requests; want failure with no partial sample", got, err, requests)
			}
		})
	}
}

func contributorSampleTransport(t *testing.T, available int, offset *int) historyRoundTripper {
	t.Helper()
	rt := historyRoundTripper(func(r *http.Request) (*http.Response, error) {
		var request struct {
			Query     string `json:"query"`
			Variables struct {
				Cursor *string `json:"sampleCursor"`
				Size   int     `json:"samplePageSize"`
			} `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			return nil, fmt.Errorf("decode sample request: %w", err)
		}
		if request.Variables.Size != min(100, 101-*offset) ||
			!strings.Contains(request.Query, "author{email}") || strings.Contains(request.Query, "associatedPullRequests") {
			t.Errorf("unexpected sample request: %+v", request)
		}
		if *offset > 0 && (request.Variables.Cursor == nil || *request.Variables.Cursor != strconv.Itoa(*offset)) {
			t.Errorf("cursor does not match *offset %d", *offset)
		}
		count := min(request.Variables.Size, available-*offset)
		nodes := make([]string, count)
		for i := range nodes {
			nodes[i] = fmt.Sprintf(`{"oid":"commit-%d","author":{"email":"author@example.com"}}`, *offset+i)
		}
		*offset += count
		body := fmt.Sprintf(`{"data":{"repository":{"object":{"history":{"nodes":[%s],"pageInfo":{"endCursor":"%d","hasNextPage":%t}}}}}}`,
			strings.Join(nodes, ","), *offset, *offset < available)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return rt
}
