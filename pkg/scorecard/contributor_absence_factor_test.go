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

package scorecard

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/checks"
	"github.com/ossf/scorecard/v5/clients"
	"github.com/ossf/scorecard/v5/clients/githubrepo"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
)

type contributorScanRoundTripper func(*http.Request) (*http.Response, error)

func (rt contributorScanRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return rt(r)
}

//nolint:paralleltest // subtests share the experimental environment
func TestContributorAbsFacAPIOnly(t *testing.T) {
	t.Setenv("SCORECARD_EXPERIMENTAL", "1")
	t.Setenv("GH_HOST", "github.com")
	for _, tt := range []struct {
		name                string
		probeMode, tooLarge bool
	}{
		{name: "historical check"},
		{name: "historical probe", probeMode: true},
		{name: "size limit check", tooLarge: true},
		{name: "size limit probe", tooLarge: true, probeMode: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sha := strings.Repeat("a", 40)
			rt, requests := contributorScanTransport(t, sha, tt.tooLarge)
			client, err := githubrepo.NewRepoClient(t.Context(), githubrepo.WithRoundTripper(rt))
			if err != nil {
				t.Fatal(err)
			}
			repo, err := githubrepo.MakeGithubRepo("github.com/owner/repo")
			if err != nil {
				t.Fatal(err)
			}
			selected := checker.CheckNameToFnMap{checks.CheckContributorAbsFac: {Fn: checks.ContributorAbsFac}}
			var selectedProbes []string
			if tt.probeMode {
				selectedProbes = []string{hasContributorAbsenceFactorAtLeastTwo.Probe}
			}
			got, err := runScorecard(t.Context(), repo, clients.HeadSHA, 3,
				selected, selectedProbes, client, nil, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			assertContributorScan(t, &got, sha, tt.tooLarge)
			wantRequests := 3
			if tt.tooLarge {
				wantRequests++
			}
			if !tt.probeMode {
				wantRequests++
				if len(got.Config.Annotations) != 1 || len(got.Checks) != 1 || got.Checks[0].Score != 1 {
					t.Errorf("annotations or scored check missing: %+v", got)
				}
			}
			if requests.Load() != int32(wantRequests) {
				t.Errorf("got %d API requests, want %d", requests.Load(), wantRequests)
			}
		})
	}
}

func contributorScanTransport(t *testing.T, sha string, tooLarge bool) (contributorScanRoundTripper, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	rt := contributorScanRoundTripper(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		var body string
		status := http.StatusOK
		switch r.URL.Path {
		case "/repos/owner/repo":
			body = `{"name":"repo","owner":{"login":"owner"},"default_branch":"main"}`
		case "/graphql":
			var request struct {
				Query     string `json:"query"`
				Variables struct {
					Revision string `json:"sampleRevision"`
					Size     int    `json:"samplePageSize"`
				} `json:"variables"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				return nil, fmt.Errorf("decode request: %w", err)
			}
			if strings.Contains(request.Query, "history") {
				if !tooLarge || request.Variables.Revision != sha || request.Variables.Size != 3 {
					t.Errorf("unexpected or unbounded sample query: %+v", request)
				}
				body = `{"data":{"repository":{"object":{"history":{"nodes":[{"oid":"1","author":{"email":"a@example.com"}},{"oid":"2","author":{"email":"b@example.com"}},{"oid":"3","author":{"email":"c@example.com"}}],"pageInfo":{"endCursor":"3","hasNextPage":false}}}}}}`
			} else {
				body = fmt.Sprintf(`{"data":{"repository":{"object":{"oid":"%s"}}}}`, sha)
			}
		case "/repos/owner/repo/contributors":
			if r.URL.Query().Get("anon") != "1" {
				t.Error("anonymous authors were not requested")
			}
			body = `[{"login":"alice","contributions":400},{"login":"bob","contributions":200},{"email":"unlinked@example.com","contributions":300}]`
			if tooLarge {
				status = http.StatusForbidden
				body = `{"message":"The history or contributor list is too large to list contributors for this repository via the API."}`
			}
		case "/repos/owner/repo/contents/scorecard.yml":
			if r.URL.Query().Get("ref") != sha {
				t.Error("annotations were not read at the scanned revision")
			}
			config := "annotations:\n  - checks: [binary-artifacts]\n    reasons:\n      - reason: test-data\n"
			body = fmt.Sprintf(`{"type":"file","encoding":"base64","content":"%s"}`, base64.StdEncoding.EncodeToString([]byte(config)))
		default:
			t.Errorf("unexpected lookup or checkout download: %s", r.URL)
			body = `{}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return rt, &requests
}

func assertContributorScan(t *testing.T, got *Result, sha string, sampled bool) {
	t.Helper()
	if got.Repo.CommitSHA != sha || len(got.Findings) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	total, source := "900", ""
	if sampled {
		total, source = "3", hasContributorAbsenceFactorAtLeastTwo.CommitSampleSource
	}
	f := &got.Findings[0]
	if f.Values[hasContributorAbsenceFactorAtLeastTwo.FactorKey] != "2" ||
		f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] != total ||
		f.Values[hasContributorAbsenceFactorAtLeastTwo.ContributionSourceKey] != source ||
		got.RawResults.ContributorAbsFacResults.UnattributedCommits != 0 ||
		got.RawResults.ContributorAbsFacResults.UsesCommitSample != sampled {
		t.Errorf("unexpected count source: %+v", got)
	}
	if sampled && !strings.Contains(f.Message, "--commit-depth sample") {
		t.Errorf("sample not disclosed: %s", f.Message)
	}
}
