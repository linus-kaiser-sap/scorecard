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
		name                          string
		probeMode, tooLarge, longTail bool
		wantRequests, wantScore       int
	}{
		{name: "historical check", wantRequests: 5, wantScore: 1},
		{name: "historical probe", probeMode: true, wantRequests: 4},
		{name: "size limit check", tooLarge: true, wantRequests: 4},
		{name: "size limit probe", tooLarge: true, probeMode: true, wantRequests: 3},
		{name: "more than five contributors needed", longTail: true, wantRequests: 5, wantScore: 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sha := strings.Repeat("a", 40)
			rt, requests := contributorScanTransport(t, sha, tt.tooLarge, tt.longTail)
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
			if requests.Load() != int32(tt.wantRequests) {
				t.Errorf("got %d API requests, want %d", requests.Load(), tt.wantRequests)
			}
			if tt.tooLarge {
				assertContributorAPIError(t, &got, err, tt.probeMode)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertContributorScan(t, &got, sha, tt.longTail)
			if !tt.probeMode && (len(got.Config.Annotations) != 1 || len(got.Checks) != 1 || got.Checks[0].Score != tt.wantScore) {
				t.Errorf("annotations or scored check missing: %+v", got)
			}
		})
	}
}

func contributorScanTransport(t *testing.T, sha string, tooLarge, longTail bool) (contributorScanRoundTripper, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	rt := contributorScanRoundTripper(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		var body string
		status := http.StatusOK
		header := make(http.Header)
		switch r.URL.Path {
		case "/repos/owner/repo":
			body = `{"name":"repo","owner":{"login":"owner"},"default_branch":"main"}`
		case "/graphql":
			var request struct {
				Query string `json:"query"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				return nil, fmt.Errorf("decode request: %w", err)
			}
			if strings.Contains(request.Query, "nodes") {
				t.Error("contributor check must not fetch individual commits")
			}
			if strings.Contains(request.Query, "totalCount") {
				total := 900
				if longTail {
					total = 10000
				}
				body = fmt.Sprintf(`{"data":{"repository":{"defaultBranchRef":{"target":{"history":{"totalCount":%d}}}}}}`, total)
			} else {
				body = fmt.Sprintf(`{"data":{"repository":{"object":{"oid":"%s"}}}}`, sha)
			}
		case "/repos/owner/repo/contributors":
			if r.URL.Query().Get("anon") != "1" || r.URL.Query().Get("per_page") != "5" {
				t.Error("anonymous authors were not requested")
			}
			body = `[{"login":"alice","contributions":400},{"login":"bob","contributions":200},{"email":"unlinked@example.com","contributions":300}]`
			if longTail {
				body = `[{"login":"a","contributions":100},{"login":"b","contributions":90},{"login":"c","contributions":80},{"login":"d","contributions":70},{"login":"e","contributions":60}]`
				header.Set("Link", `<https://api.github.com/repos/owner/repo/contributors?page=2>; rel="next"`)
			}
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
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	return rt, &requests
}

func assertContributorScan(t *testing.T, got *Result, sha string, longTail bool) {
	t.Helper()
	if got.Repo.CommitSHA != sha || len(got.Findings) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	f := &got.Findings[0]
	if longTail {
		if f.Values[hasContributorAbsenceFactorAtLeastTwo.FactorKey] != "" ||
			f.Values[hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey] != "6" ||
			f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] != "10000" {
			t.Errorf("incorrect bound: %+v", f)
		}
	} else if f.Values[hasContributorAbsenceFactorAtLeastTwo.FactorKey] != "2" ||
		f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] != "900" {
		t.Errorf("unexpected count source: %+v", got)
	}
	if len(got.RawResults.ContributorAbsFacResults.ContributorCommitCounts) > 5 {
		t.Error("more than five contributors fetched")
	}
}

func assertContributorAPIError(t *testing.T, got *Result, err error, probeMode bool) {
	t.Helper()
	if !probeMode {
		if err != nil || len(got.Checks) != 1 || len(got.Findings) != 0 {
			t.Fatalf("unexpected failed check: %+v, %v", got, err)
		}
		err = got.Checks[0].Error
	}
	if err == nil || !strings.Contains(err.Error(), "history or contributor list is too large") {
		t.Errorf("expected original contributor API size-limit error, got %v", err)
	}
}
