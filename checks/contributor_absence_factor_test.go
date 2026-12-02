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
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"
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

//nolint:paralleltest // subtests share the experimental environment
func TestContributorAbsFacIncompleteAttribution(t *testing.T) {
	t.Setenv("SCORECARD_EXPERIMENTAL", "1")
	for _, tt := range []struct {
		counts  map[string]int
		name    string
		factor  string
		lower   string
		upper   string
		outcome finding.Outcome
		unknown int
		score   int
	}{
		{
			name: "dominant author", counts: map[string]int{"alice": 9}, unknown: 1,
			factor: "1", outcome: finding.OutcomeFalse, score: 0,
		},
		{
			name: "stable factor two", counts: map[string]int{"a": 4, "b": 3, "c": 3}, unknown: 1,
			factor: "2", outcome: finding.OutcomeTrue, score: 1,
		},
		{
			name: "stable factor three", counts: map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2}, unknown: 1,
			factor: "3", outcome: finding.OutcomeTrue, score: 4,
		},
		{
			name: "stable factor four", counts: map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2},
			unknown: 1, factor: "4", outcome: finding.OutcomeTrue, score: 8,
		},
		{
			name:    "stable factor five",
			counts:  map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			unknown: 1, factor: "5", outcome: finding.OutcomeTrue, score: 10,
		},
		{
			name:    "stable top score with an uncertain factor",
			counts:  map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			unknown: 2, lower: "5", upper: "6", outcome: finding.OutcomeTrue, score: 10,
		},
		{
			name: "uncertain score with a true probe", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1},
			unknown: 1, lower: "2", upper: "3", outcome: finding.OutcomeTrue, score: -1,
		},
		{name: "single anonymous commit", unknown: 1, factor: "1", outcome: finding.OutcomeFalse, score: 0},
		{
			name: "two anonymous commits", unknown: 2, lower: "1", upper: "2",
			outcome: finding.OutcomeNotAvailable, score: -1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
			var commits []clients.Commit
			for author, count := range tt.counts {
				for range count {
					commits = append(commits, clients.Commit{Author: clients.User{Login: author}})
				}
			}
			for range tt.unknown {
				commits = append(commits, clients.Commit{})
			}
			repo.EXPECT().ListCommits().Return(commits, nil)
			got := ContributorAbsFac(&checker.CheckRequest{
				Ctx: t.Context(), RepoClient: repo, Dlogger: &scut.TestDetailLogger{},
			})
			if got.Error != nil || got.Score != tt.score || len(got.Findings) != 1 {
				t.Fatalf("unexpected result: %+v; want score %d", got, tt.score)
			}
			f := &got.Findings[0]
			if f.Outcome != tt.outcome {
				t.Errorf("outcome = %s, want %s", f.Outcome, tt.outcome)
			}
			values := map[string]string{hasContributorAbsenceFactorAtLeastTwo.FactorKey: tt.factor}
			if tt.factor == "" {
				values = map[string]string{
					hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey: tt.lower,
					hasContributorAbsenceFactorAtLeastTwo.UpperBoundKey: tt.upper,
				}
			}
			values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] = strconv.Itoa(len(commits))
			if diff := cmp.Diff(values, f.Values); diff != "" {
				t.Errorf("factor values mismatch (-want +got):\n%s", diff)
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

//nolint:paralleltest // subtests share the experimental environment
func TestContributorAbsFacOutput(t *testing.T) {
	t.Setenv("SCORECARD_EXPERIMENTAL", "1")
	for _, tt := range []struct {
		counts  map[string]int
		name    string
		message string
		reason  string
		unknown int
		score   int
	}{
		{
			name: "dominant contributor", counts: map[string]int{"alice": 3}, unknown: 1, score: 0,
			message: "alice (3) makes up 3 of 4 commits; unattributed: 1",
			reason:  "1 contributor is responsible for over 50% of the last 4 commits",
		},
		{
			name: "equal contributors", counts: map[string]int{"bob": 2, "alice": 2}, score: 1,
			message: "alice (2), bob (2) make up 4 of 4 commits",
			reason:  "2 contributors are responsible for over 50% of the last 4 commits",
		},
		{
			name: "ambiguous contributor", counts: map[string]int{"alice": 1}, unknown: 1, score: -1,
			message: "alice (1) makes up 1 of 2 commits; unattributed: 1",
			reason: "Between 1 and 2 contributors account for over 50% of the last 2 commits; " +
				"missing author identities could change the score",
		},
		{name: "no commits", score: -1, message: "No commits checked", reason: "No commits checked"},
		{
			name: "lodash sample", score: 1,
			counts: map[string]int{
				"jonchurch": 11, "UlisesGascon": 7, "falsyvalues": 3, "jdalton": 3, "frontman-git": 2,
				"JetProc": 1, "mughees-raza": 1, "rajwinder-dev": 1, "zadevhub": 1,
			},
			message: "jonchurch (11), UlisesGascon (7) make up 18 of 30 commits",
			reason:  "2 contributors are responsible for over 50% of the last 30 commits",
		},
		{
			name: "capped at five names", score: 10,
			counts:  map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1},
			message: "a (1), b (1), c (1), d (1), e (1) make up 5 of 10 commits; only the top 5 contributors are shown",
			reason:  "6 contributors are responsible for over 50% of the last 10 commits",
		},
		{
			name: "uncertain factor with a stable score", unknown: 2, score: 10,
			counts: map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			message: "a (2), b (2), c (2), d (2), e (2) make up 10 of 20 commits; " +
				"only the top 5 contributors are shown; unattributed: 2",
			reason: "Between 5 and 6 contributors account for over 50% of the last 20 commits",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
			var commits []clients.Commit
			for author, count := range tt.counts {
				for range count {
					commits = append(commits, clients.Commit{Author: clients.User{Login: author}})
				}
			}
			for range tt.unknown {
				commits = append(commits, clients.Commit{})
			}
			repo.EXPECT().ListCommits().Return(commits, nil)
			got := ContributorAbsFac(&checker.CheckRequest{
				Ctx: t.Context(), RepoClient: repo, Dlogger: &scut.TestDetailLogger{},
			})
			if got.Error != nil || got.Score != tt.score || len(got.Findings) != 1 {
				t.Fatalf("unexpected result: %+v; want score %d", got, tt.score)
			}
			if got.Reason != tt.reason || got.Findings[0].Message != tt.message {
				t.Errorf("reason = %q, message = %q; want %q, %q", got.Reason, got.Findings[0].Message, tt.reason, tt.message)
			}
		})
	}
}
