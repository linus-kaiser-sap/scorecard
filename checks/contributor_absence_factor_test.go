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
		{name: "factor two", authors: []string{"alice", "bob", "charlie"}, factor: "2", score: 1},
		{name: "factor three", authors: []string{"a", "b", "c", "d", "e"}, factor: "3", score: 4},
		{name: "factor four", authors: []string{"a", "b", "c", "d", "e", "f", "g"}, factor: "4", score: 8},
		{name: "factor five", authors: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}, factor: "5", score: 10},
		{name: "above five", authors: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}, factor: "6", score: 10},
		{name: "bot authors count normally", authors: []string{"dependabot[bot]", "alice"}, factor: "1", score: 0},
		{name: "no commits", score: checker.InconclusiveResultScore},
		{name: "missing author", authors: []string{"alice", ""}, factor: "1", score: 0},
		{name: "API failure", err: errors.New("contributor counts unavailable"), score: checker.InconclusiveResultScore},
	} {
		t.Run(tt.name, func(t *testing.T) {
			counts := make([]clients.ContributorCommitCount, 0, len(tt.authors))
			for _, author := range tt.authors {
				counts = append(counts, clients.ContributorCommitCount{Login: author, Commits: 1})
			}
			repo := &scut.ContributorCommitCounter{Counts: counts, Err: tt.err}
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
			if len(raw.ContributorAbsFacResults.ContributorCommitCounts) != len(tt.authors) {
				t.Error("contributor counts were not stored in RawResults")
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
			name:    "worst case top score",
			counts:  map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			unknown: 2, factor: "5", outcome: finding.OutcomeTrue, score: 10,
		},
		{
			name: "unattributed author remains separate", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1},
			unknown: 1, factor: "3", outcome: finding.OutcomeTrue, score: 4,
		},
		{
			name: "unattributed below the leading author", counts: map[string]int{"a": 4, "b": 2, "c": 2}, unknown: 2,
			factor: "2", outcome: finding.OutcomeTrue, score: 1,
		},
		{
			name: "worst case reaches exactly half", counts: map[string]int{"a": 3, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1},
			unknown: 2, factor: "2", outcome: finding.OutcomeTrue, score: 1,
		},
		{
			name: "unattributed has exactly half", counts: map[string]int{"a": 1, "b": 1}, unknown: 2,
			factor: "1", outcome: finding.OutcomeFalse, score: 0,
		},
		{
			name: "unattributed dominates", counts: map[string]int{"a": 1}, unknown: 9,
			factor: "1", outcome: finding.OutcomeFalse, score: 0,
		},
		{name: "single anonymous commit", unknown: 1, factor: "1", outcome: finding.OutcomeFalse, score: 0},
		{
			name: "two anonymous commits", unknown: 2, factor: "1",
			outcome: finding.OutcomeFalse, score: 0,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var counts []clients.ContributorCommitCount
			for author, count := range tt.counts {
				counts = append(counts, clients.ContributorCommitCount{Login: author, Commits: count})
			}
			if tt.unknown > 0 {
				counts = append(counts, clients.ContributorCommitCount{Commits: tt.unknown})
			}
			repo := &scut.ContributorCommitCounter{Counts: counts}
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
			values := map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey: tt.factor,
			}
			values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] = strconv.Itoa(tt.unknown + sumContributorCounts(tt.counts))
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
			message: "alice (3) makes up 3 of 4 commits",
			reason:  "1 contributor is responsible for at least 50% of 4 historical commits",
		},
		{
			name: "equal contributors", counts: map[string]int{"bob": 2, "alice": 2}, score: 0,
			message: "alice (2) makes up 2 of 4 commits",
			reason:  "1 contributor is responsible for at least 50% of 4 historical commits",
		},
		{
			name: "half from an identified contributor", counts: map[string]int{"alice": 1}, unknown: 1, score: 0,
			message: "alice (1) makes up 1 of 2 commits",
			reason:  "1 contributor is responsible for at least 50% of 2 historical commits",
		},
		{name: "no commits", score: -1, message: "No commits checked", reason: "No commits checked"},
		{
			name: "unattributed sorted among identified contributors", unknown: 43, score: 8,
			counts:  map[string]int{"A": 100, "B": 54, "C": 22, "D": 21, "E": 20, "F": 20, "G": 20, "H": 20, "I": 20, "J": 20, "K": 20, "L": 20},
			message: "A (100), B (54), total unattributed: 43, C (22) make up 219 of 400 commits",
			reason:  "4 contributors are responsible for at least 50% of 400 historical commits",
		},
		{
			name: "unattributed reaches exactly half with the leading author", unknown: 2, score: 1,
			counts:  map[string]int{"A": 3, "B": 1, "C": 1, "D": 1, "E": 1, "F": 1},
			message: "A (3), total unattributed: 2 make up 5 of 10 commits",
			reason:  "2 contributors are responsible for at least 50% of 10 historical commits",
		},
		{
			name: "only unattributed", unknown: 2, score: 0,
			message: "total unattributed: 2 makes up 2 of 2 commits",
			reason:  "1 contributor is responsible for at least 50% of 2 historical commits",
		},
		{
			name: "lodash sample", score: 1,
			counts: map[string]int{
				"jonchurch": 11, "UlisesGascon": 7, "falsyvalues": 3, "jdalton": 3, "frontman-git": 2,
				"JetProc": 1, "mughees-raza": 1, "rajwinder-dev": 1, "zadevhub": 1,
			},
			message: "jonchurch (11), UlisesGascon (7) make up 18 of 30 commits",
			reason:  "2 contributors are responsible for at least 50% of 30 historical commits",
		},
		{
			name: "capped at five names", score: 10,
			counts:  map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1, "k": 1},
			message: "a (1), b (1), c (1), d (1), e (1) make up 5 of 11 commits; only the top 5 contributors are shown",
			reason:  "6 contributors are responsible for at least 50% of 11 historical commits",
		},
		{
			name: "worst case with a top score", unknown: 2, score: 10,
			counts:  map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			message: "a (2), b (2), c (2), d (2), e (2) make up 10 of 20 commits",
			reason:  "5 contributors are responsible for at least 50% of 20 historical commits",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var counts []clients.ContributorCommitCount
			for author, count := range tt.counts {
				counts = append(counts, clients.ContributorCommitCount{Login: author, Commits: count})
			}
			if tt.unknown > 0 {
				counts = append(counts, clients.ContributorCommitCount{Commits: tt.unknown})
			}
			repo := &scut.ContributorCommitCounter{Counts: counts}
			got := ContributorAbsFac(&checker.CheckRequest{
				Ctx: t.Context(), RepoClient: repo, Dlogger: &scut.TestDetailLogger{},
			})
			if got.Error != nil || got.Score != tt.score || len(got.Findings) != 1 {
				t.Fatalf("unexpected result: %+v; want score %d", got, tt.score)
			}
			message := tt.message
			reason := tt.reason
			if got.Reason != reason || got.Findings[0].Message != message {
				t.Errorf("reason = %q, message = %q; want %q, %q", got.Reason, got.Findings[0].Message, reason, message)
			}
		})
	}
}

func sumContributorCounts(counts map[string]int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}

//nolint:paralleltest // subtests share the experimental environment
func TestContributorAbsFacTopFive(t *testing.T) {
	t.Setenv("SCORECARD_EXPERIMENTAL", "1")
	for _, tt := range []struct {
		name   string
		factor string
		counts []int
		score  int
	}{
		{name: "factor one", counts: []int{500, 100, 90, 80, 70}, factor: "1", score: 0},
		{name: "factor two", counts: []int{400, 200, 100, 90, 80}, factor: "2", score: 1},
		{name: "factor three", counts: []int{200, 150, 150, 100, 90}, factor: "3", score: 4},
		{name: "factor four", counts: []int{150, 140, 130, 100, 90}, factor: "4", score: 8},
		{name: "factor five", counts: []int{110, 100, 100, 100, 90}, factor: "5", score: 10},
		{name: "greater than five", counts: []int{100, 90, 80, 70, 60}, score: 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			total := 1000
			counts := make([]clients.ContributorCommitCount, len(tt.counts))
			for i, count := range tt.counts {
				counts[i] = clients.ContributorCommitCount{Login: strconv.Itoa(i), Commits: count}
			}
			repo := &scut.ContributorCommitCounter{Counts: counts, TotalCommits: &total, Truncated: true}
			got := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo, Dlogger: &scut.TestDetailLogger{}})
			if got.Error != nil || got.Score != tt.score || len(got.Findings) != 1 {
				t.Fatalf("unexpected score using independent total: %+v, want %d", got, tt.score)
			}
			values := got.Findings[0].Values
			if values[hasContributorAbsenceFactorAtLeastTwo.FactorKey] != tt.factor ||
				values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] != "1000" {
				t.Errorf("unexpected finding values: %v", values)
			}
			if tt.factor == "" && values[hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey] != "6" {
				t.Errorf("factor above five must be a bound: %v", values)
			}
		})
	}
}
