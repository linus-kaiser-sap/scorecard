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

package checks

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/clients"
	mockrepo "github.com/ossf/scorecard/v5/clients/mockclients"
	sce "github.com/ossf/scorecard/v5/errors"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
	scut "github.com/ossf/scorecard/v5/utests"
)

//nolint:paralleltest // subtests share the experimental environment
func TestContributorAbsFac(t *testing.T) {
	t.Setenv("SCORECARD_EXPERIMENTAL", "1")
	for _, tt := range []struct {
		err     error
		name    string
		factor  string
		authors []string
		score   int
	}{
		{name: "single author", authors: []string{"alice"}, factor: "1", score: 0},
		{name: "factor two", authors: []string{"alice", "bob"}, factor: "2", score: 1},
		{name: "factor three", authors: []string{"a", "b", "c", "d"}, factor: "3", score: 4},
		{name: "factor four", authors: []string{"a", "b", "c", "d", "e", "f"}, factor: "4", score: 8},
		{name: "factor five", authors: []string{"a", "b", "c", "d", "e", "f", "g", "h"}, factor: "5", score: 10},
		{name: "above five", authors: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}, factor: "6", score: 10},
		{name: "bot authors count normally", authors: []string{"dependabot[bot]", "alice"}, factor: "2", score: 1},
		{name: "no commits", score: checker.InconclusiveResultScore},
		{name: "missing author", authors: []string{"alice", ""}, score: checker.InconclusiveResultScore},
		{name: "API failure", err: errors.New("history unavailable"), score: checker.InconclusiveResultScore},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
			commits := make([]clients.Commit, 0, len(tt.authors))
			for _, author := range tt.authors {
				commits = append(commits, clients.Commit{
					Author: clients.User{Login: author}, Committer: clients.User{Login: "merger"},
				})
			}
			repo.EXPECT().ListCommits().Return(commits, tt.err)
			raw := checker.RawResults{}
			req := &checker.CheckRequest{Ctx: t.Context(), RepoClient: repo, RawResults: &raw, Dlogger: &scut.TestDetailLogger{}}
			got := ContributorAbsFac(req)
			if got.Name != CheckContributorAbsFac || got.Score != tt.score {
				t.Fatalf("unexpected result: %+v; want score %d", got, tt.score)
			}
			if tt.err != nil {
				if !errors.Is(got.Error, sce.ErrScorecardInternal) || len(got.Findings) != 0 {
					t.Errorf("API failure returned unexpected result: %+v", got)
				}
				return
			}
			if got.Error != nil || len(got.Findings) != 1 {
				t.Fatalf("unexpected result: %+v", got)
			}
			f := &got.Findings[0]
			if f.Probe != hasContributorAbsenceFactorAtLeastTwo.Probe ||
				f.Values[hasContributorAbsenceFactorAtLeastTwo.FactorKey] != tt.factor {
				t.Errorf("unexpected finding: %+v", f)
			}
			if (tt.factor == "") != (f.Outcome == finding.OutcomeNotAvailable) {
				t.Errorf("outcome = %s for expected factor %q", f.Outcome, tt.factor)
			}
			if len(raw.ContributorAbsFacResults.DefaultBranchCommits) != len(commits) {
				t.Error("collected commits were not stored in RawResults")
			}
		})
	}
}

//nolint:paralleltest // modifies the experimental environment
func TestContributorAbsFacExperimentalGate(t *testing.T) {
	unsetExperimental(t)
	repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
	got := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo, Dlogger: &scut.TestDetailLogger{}})
	if !errors.Is(got.Error, sce.ErrUnsupportedCheck) || got.Score != checker.InconclusiveResultScore {
		t.Errorf("experimental gate returned unexpected result: %+v", got)
	}
}
