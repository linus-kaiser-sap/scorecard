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

package hasContributorAbsenceFactorAtLeastTwo

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/probes/internal/utils/test"
	"github.com/ossf/scorecard/v5/probes/internal/utils/uerror"
)

func TestRun(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		counts  map[string]int
		name    string
		factor  string
		outcome finding.Outcome
		unknown int
	}{
		{name: "no commits", outcome: finding.OutcomeNotAvailable},
		{name: "empty counts", counts: map[string]int{}, outcome: finding.OutcomeNotAvailable},
		{name: "single author", counts: map[string]int{"alice": 1}, factor: "1", outcome: finding.OutcomeFalse},
		{
			name: "dominant author", counts: map[string]int{"alice": 1, "bob": 10, "charlie": 1},
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name: "exactly half is sufficient", counts: map[string]int{"alice": 5, "bob": 5},
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name: "factor two", counts: map[string]int{"alice": 4, "bob": 3, "charlie": 3},
			factor: "2", outcome: finding.OutcomeTrue,
		},
		{
			name: "odd total", counts: map[string]int{"alice": 2, "bob": 2, "charlie": 1},
			factor: "2", outcome: finding.OutcomeTrue,
		},
		{
			name: "factor three", counts: map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2},
			factor: "3", outcome: finding.OutcomeTrue,
		},
		{
			name: "factor four", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1},
			factor: "4", outcome: finding.OutcomeTrue,
		},
		{
			name: "factor five", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1},
			factor: "5", outcome: finding.OutcomeTrue,
		},
		{
			name:   "factor above five is preserved",
			counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1, "k": 1},
			factor: "6", outcome: finding.OutcomeTrue,
		},
		{
			name: "bot authors count normally", counts: map[string]int{"dependabot[bot]": 6, "alice": 4},
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name: "missing authors cannot change factor", counts: map[string]int{"alice": 9}, unknown: 1,
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name: "identified author has exactly half", counts: map[string]int{"alice": 1}, unknown: 1,
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name:   "unattributed author remains separate",
			counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1}, unknown: 1,
			factor: "3", outcome: finding.OutcomeTrue,
		},
		{
			name:    "unattributed tied with known contributors",
			counts:  map[string]int{"a": 2, "b": 2, "c": 2, "d": 2, "e": 2, "f": 2, "g": 2, "h": 2, "i": 2},
			unknown: 2, factor: "5", outcome: finding.OutcomeTrue,
		},
		{
			name: "unattributed below the leading author", counts: map[string]int{"a": 4, "b": 2, "c": 2}, unknown: 2,
			factor: "2", outcome: finding.OutcomeTrue,
		},
		{
			name: "worst case reaches exactly half", counts: map[string]int{"a": 3, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1},
			unknown: 2, factor: "2", outcome: finding.OutcomeTrue,
		},
		{
			name: "unattributed has exactly half", counts: map[string]int{"a": 1, "b": 1}, unknown: 2,
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{
			name: "unattributed dominates", counts: map[string]int{"a": 1}, unknown: 9,
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{name: "single missing author", unknown: 1, factor: "1", outcome: finding.OutcomeFalse},
		{name: "only missing authors", unknown: 2, factor: "1", outcome: finding.OutcomeFalse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw := &checker.RawResults{ContributorAbsFacResults: checker.ContributorAbsFacData{
				AuthorCommitCounts: tt.counts, UnattributedCommits: tt.unknown,
			}}
			findings, name, err := Run(raw)
			if err != nil {
				t.Fatal(err)
			}
			if name != Probe {
				t.Errorf("probe name = %q, want %q", name, Probe)
			}
			test.AssertOutcomes(t, findings, []finding.Outcome{tt.outcome})
			f := &findings[0]
			total := tt.unknown
			for _, count := range tt.counts {
				total += count
			}
			values := map[string]string{TotalCommitsKey: strconv.Itoa(total)}
			if tt.factor != "" {
				values[FactorKey] = tt.factor
			}
			if diff := cmp.Diff(values, f.Values); diff != "" {
				t.Errorf("factor values mismatch (-want +got):\n%s", diff)
			}
			if (f.Remediation != nil) != (tt.outcome == finding.OutcomeFalse) {
				t.Errorf("unexpected remediation for outcome %s", tt.outcome)
			}
		})
	}
}

// Compare the worst-case factor against every assignment of a small number of unknown
// commits, using exhaustive subsets rather than the probe's sorting algorithm.
func TestFactorAgainstAssignments(t *testing.T) {
	t.Parallel()
	for _, known := range [][]int{{}, {1}, {2, 1}, {2, 2}, {1, 1, 1}, {3, 2, 1}, {2, 2, 2}} {
		for unknown := 0; unknown <= 3; unknown++ {
			t.Run(fmt.Sprintf("known_%v_unknown_%d", known, unknown), func(t *testing.T) {
				t.Parallel()
				authors := make(map[string]int, len(known))
				for i, count := range known {
					authors[strconv.Itoa(i)] = count
				}
				// At most one new author per unknown commit is needed to enumerate
				// all assignments among unknown authors, excluding known authors.
				counts := append(slices.Clone(known), make([]int, unknown)...)
				want := len(counts) + 1
				var assign func(int)
				assign = func(remaining int) {
					if remaining == 0 {
						factor := factorBySubsets(counts)
						want = min(want, factor)
						return
					}
					for i := len(known); i < len(counts); i++ {
						counts[i]++
						assign(remaining - 1)
						counts[i]--
					}
				}
				assign(unknown)
				got := calculateFactor(authors, unknown)
				if got != want {
					t.Errorf("factor = %d, want %d", got, want)
				}
			})
		}
	}
}

func factorBySubsets(counts []int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	if total == 0 {
		return 0
	}
	factor := len(counts)
	for subset := 1; subset < 1<<len(counts); subset++ {
		covered := 0
		for i, count := range counts {
			if subset&(1<<i) != 0 {
				covered += count
			}
		}
		if covered >= total-total/2 {
			factor = min(factor, bits.OnesCount(uint(subset)))
		}
	}
	return factor
}

func TestRunNilRaw(t *testing.T) {
	t.Parallel()
	findings, name, err := Run(nil)
	if !errors.Is(err, uerror.ErrNil) {
		t.Fatalf("error = %v, want wrapped %v", err, uerror.ErrNil)
	}
	if findings != nil || name != "" {
		t.Errorf("Run(nil) returned findings %v and name %q", findings, name)
	}
}

func TestRunContributionSummary(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		counts  map[string]int
		name    string
		message string
		unknown int
	}{
		{name: "no commits", message: "No commits checked"},
		{
			name: "unattributed sorted among identified contributors", unknown: 43,
			counts:  map[string]int{"A": 100, "B": 54, "C": 22, "D": 21, "E": 20, "F": 20, "G": 20, "H": 20, "I": 20, "J": 20, "K": 20, "L": 20},
			message: "A (100), B (54), total unattributed: 43, C (22) make up 219 of 400 commits",
		},
		{
			name: "unattributed reaches exactly half with the leading author", unknown: 2,
			counts:  map[string]int{"A": 3, "B": 1, "C": 1, "D": 1, "E": 1, "F": 1},
			message: "A (3), total unattributed: 2 make up 5 of 10 commits",
		},
		{
			name: "unattributed tie uses alphabetical ordering", unknown: 2,
			counts:  map[string]int{"zoe": 2, "alice": 2, "bob": 1},
			message: "alice (2), total unattributed: 2 make up 4 of 7 commits",
		},
		{
			name: "identified author with the unattributed label remains separate", unknown: 2,
			counts:  map[string]int{"total unattributed": 2, "zoe": 2, "alice": 1},
			message: "total unattributed (2), total unattributed: 2 make up 4 of 7 commits",
		},
		{
			name: "single unattributed commit", unknown: 1,
			message: "total unattributed: 1 makes up 1 of 1 commit",
		},
		{
			name: "unattributed counts toward the five contributor limit", unknown: 2,
			counts:  map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1, "k": 1},
			message: "total unattributed: 2, a (1), b (1), c (1), d (1) make up 6 of 13 commits; only the top 5 contributors are shown",
		},
		{name: "single commit", counts: map[string]int{"alice": 1}, message: "alice (1) makes up 1 of 1 commit"},
		{
			name: "most active first", counts: map[string]int{"alice": 1, "bob": 10},
			message: "bob (10) makes up 10 of 11 commits",
		},
		{
			name: "alphabetical ties", counts: map[string]int{"zoe": 1, "bob": 3, "alice": 3},
			message: "alice (3), bob (3) make up 6 of 7 commits",
		},
		{
			name: "unattributed included in total", counts: map[string]int{"alice": 9}, unknown: 1,
			message: "alice (9) makes up 9 of 10 commits",
		},
		{
			name: "only unattributed", unknown: 2,
			message: "total unattributed: 2 makes up 2 of 2 commits",
		},
		{
			name: "bot accounts", counts: map[string]int{"alice": 1, "dependabot[bot]": 2},
			message: "dependabot[bot] (2) makes up 2 of 3 commits",
		},
		{
			name: "email identities", counts: map[string]int{"bob@example.org": 1, "alice@example.org": 2},
			message: "alice@example.org (2) makes up 2 of 3 commits",
		},
		{
			name: "exactly half needs no further contributor", counts: map[string]int{"alice": 5, "bob": 5},
			message: "alice (5) makes up 5 of 10 commits",
		},
		{
			name:    "four contributors reach exactly half",
			counts:  map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1},
			message: "a (1), b (1), c (1), d (1) make up 4 of 8 commits",
		},
		{
			name:    "six contributors needed but only five shown",
			counts:  map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1, "k": 1},
			message: "a (1), b (1), c (1), d (1), e (1) make up 5 of 11 commits; only the top 5 contributors are shown",
		},
		{
			name: "unattributed contributor dominates", counts: map[string]int{"alice": 1}, unknown: 9,
			message: "total unattributed: 9 makes up 9 of 10 commits",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			findings, _, err := Run(&checker.RawResults{ContributorAbsFacResults: checker.ContributorAbsFacData{
				AuthorCommitCounts: tt.counts, UnattributedCommits: tt.unknown,
			}})
			if err != nil || len(findings) != 1 {
				t.Fatalf("Run returned %v, %v", findings, err)
			}
			if findings[0].Message != tt.message {
				t.Errorf("message = %q, want %q", findings[0].Message, tt.message)
			}
		})
	}
}
