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

package evaluation

import (
	"strings"
	"testing"

	"github.com/ossf/scorecard/v5/checker"
	sce "github.com/ossf/scorecard/v5/errors"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/internal/checknames"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
	scut "github.com/ossf/scorecard/v5/utests"
)

func TestContributorAbsFacSampled(t *testing.T) {
	t.Parallel()
	for _, empty := range []bool{false, true} {
		t.Run(map[bool]string{false: "sampled score", true: "empty sample"}[empty], func(t *testing.T) {
			t.Parallel()
			f := factorFinding(finding.OutcomeTrue, "2")
			f.Values[hasContributorAbsenceFactorAtLeastTwo.ContributionSourceKey] = hasContributorAbsenceFactorAtLeastTwo.CommitSampleSource
			f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] = "3"
			f.Message = "GitHub contributor API size limit; using a --commit-depth sample. No commits checked"
			if empty {
				f.Outcome = finding.OutcomeNotAvailable
				f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey] = "0"
				delete(f.Values, hasContributorAbsenceFactorAtLeastTwo.FactorKey)
			}
			dl := scut.TestDetailLogger{}
			got := ContributorAbsFac(checknames.ContributorAbsFac, []finding.Finding{f}, &dl)
			if got.Error != nil {
				t.Fatalf("sample returned error: %v", got.Error)
			}
			if empty {
				if got.Score != checker.InconclusiveResultScore || got.Reason != f.Message {
					t.Errorf("unexpected empty sample: %+v", got)
				}
			} else if got.Score != 1 || !strings.Contains(got.Reason, "3 sampled commits") || !strings.Contains(got.Reason, "--commit-depth sample") {
				t.Errorf("sample source not reflected in score and reason: %+v", got)
			}
		})
	}
}

func factorFinding(outcome finding.Outcome, factor string) finding.Finding {
	return finding.Finding{
		Probe:   hasContributorAbsenceFactorAtLeastTwo.Probe,
		Outcome: outcome,
		Values:  map[string]string{hasContributorAbsenceFactorAtLeastTwo.FactorKey: factor},
	}
}

func boundFinding(outcome finding.Outcome, lower, upper string) finding.Finding {
	return finding.Finding{
		Probe:   hasContributorAbsenceFactorAtLeastTwo.Probe,
		Outcome: outcome,
		Values: map[string]string{
			hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey: lower,
			hasContributorAbsenceFactorAtLeastTwo.UpperBoundKey: upper,
		},
	}
}

func TestContributorAbsFacBoundScores(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		lower   string
		upper   string
		outcome finding.Outcome
		score   int
	}{
		{lower: "1", upper: "1", outcome: finding.OutcomeFalse, score: 0},
		{lower: "2", upper: "2", outcome: finding.OutcomeTrue, score: 1},
		{lower: "1", upper: "2", outcome: finding.OutcomeNotAvailable, score: -1},
		{lower: "2", upper: "3", outcome: finding.OutcomeTrue, score: -1},
		{lower: "3", upper: "4", outcome: finding.OutcomeTrue, score: -1},
		{lower: "4", upper: "5", outcome: finding.OutcomeTrue, score: -1},
		{lower: "1", upper: "10", outcome: finding.OutcomeNotAvailable, score: -1},
		{lower: "5", upper: "6", outcome: finding.OutcomeTrue, score: 10},
		{lower: "5", upper: "50", outcome: finding.OutcomeTrue, score: 10},
	} {
		t.Run(tt.lower+"_to_"+tt.upper, func(t *testing.T) {
			t.Parallel()
			dl := scut.TestDetailLogger{}
			got := ContributorAbsFac(checknames.ContributorAbsFac,
				[]finding.Finding{boundFinding(tt.outcome, tt.lower, tt.upper)}, &dl)
			want := scut.TestReturn{Score: tt.score}
			reason := "contributor absence factor is between " + tt.lower + " and " + tt.upper
			if tt.lower == tt.upper {
				reason = "contributor absence factor is " + tt.lower
			}
			switch tt.score {
			case checker.InconclusiveResultScore:
				want.NumberOfWarn = 1
				reason += "; missing author identities could change the score"
			case checker.MaxResultScore:
				want.NumberOfInfo = 1
			default:
				want.NumberOfWarn = 1
			}
			scut.ValidateTestReturn(t, tt.lower, &want, &got, &dl)
			if got.Reason != reason {
				t.Errorf("reason = %q, want %q", got.Reason, reason)
			}
		})
	}
}

func TestContributorAbsFacScores(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		factor  string
		outcome finding.Outcome
		score   int
	}{
		{factor: "1", outcome: finding.OutcomeFalse, score: 0},
		{factor: "2", outcome: finding.OutcomeTrue, score: 1},
		{factor: "3", outcome: finding.OutcomeTrue, score: 4},
		{factor: "4", outcome: finding.OutcomeTrue, score: 8},
		{factor: "5", outcome: finding.OutcomeTrue, score: 10},
		{factor: "6", outcome: finding.OutcomeTrue, score: 10},
		{factor: "50", outcome: finding.OutcomeTrue, score: 10},
	} {
		t.Run("factor_"+tt.factor, func(t *testing.T) {
			t.Parallel()
			dl := scut.TestDetailLogger{}
			got := ContributorAbsFac(checknames.ContributorAbsFac, []finding.Finding{factorFinding(tt.outcome, tt.factor)}, &dl)
			want := scut.TestReturn{Score: tt.score, NumberOfWarn: 1}
			if tt.score == checker.MaxResultScore {
				want.NumberOfWarn = 0
				want.NumberOfInfo = 1
			}
			scut.ValidateTestReturn(t, tt.factor, &want, &got, &dl)
			if got.Name != checknames.ContributorAbsFac || got.Reason != "contributor absence factor is "+tt.factor {
				t.Errorf("unexpected result: %+v", got)
			}
		})
	}
}

func TestContributorAbsFacUnavailable(t *testing.T) {
	t.Parallel()
	dl := scut.TestDetailLogger{}
	f := finding.Finding{
		Probe:   hasContributorAbsenceFactorAtLeastTwo.Probe,
		Outcome: finding.OutcomeNotAvailable,
		Message: "Some commits have no author identity.",
	}
	got := ContributorAbsFac(checknames.ContributorAbsFac, []finding.Finding{f}, &dl)
	want := scut.TestReturn{Score: checker.InconclusiveResultScore, NumberOfWarn: 1}
	scut.ValidateTestReturn(t, "unavailable", &want, &got, &dl)
	if got.Reason != f.Message {
		t.Errorf("reason = %q, want %q", got.Reason, f.Message)
	}
}

func TestContributorAbsFacInvalidFindings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		findings []finding.Finding
	}{
		{name: "missing findings"},
		{name: "wrong probe", findings: []finding.Finding{{Probe: "wrong", Outcome: finding.OutcomeTrue}}},
		{name: "duplicate findings", findings: []finding.Finding{
			factorFinding(finding.OutcomeTrue, "2"), factorFinding(finding.OutcomeTrue, "2"),
		}},
		{name: "extra probe", findings: []finding.Finding{
			factorFinding(finding.OutcomeTrue, "2"), {Probe: "wrong", Outcome: finding.OutcomeTrue},
		}},
		{name: "missing value", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
		}}},
		{name: "empty value", findings: []finding.Finding{factorFinding(finding.OutcomeTrue, "")}},
		{name: "non-numeric value", findings: []finding.Finding{factorFinding(finding.OutcomeTrue, "two")}},
		{name: "zero factor", findings: []finding.Finding{factorFinding(finding.OutcomeFalse, "0")}},
		{name: "negative factor", findings: []finding.Finding{factorFinding(finding.OutcomeFalse, "-1")}},
		{name: "contradictory true outcome", findings: []finding.Finding{factorFinding(finding.OutcomeTrue, "1")}},
		{name: "contradictory false outcome", findings: []finding.Finding{factorFinding(finding.OutcomeFalse, "2")}},
		{name: "unexpected outcome", findings: []finding.Finding{factorFinding(finding.OutcomeError, "2")}},
		{name: "non-numeric commit total", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey:       "2",
				hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey: "two",
			},
		}}},
		{name: "negative commit total", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey:       "2",
				hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey: "-1",
			},
		}}},
		{name: "zero commit total with a factor", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeFalse,
			Values: map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey:       "1",
				hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey: "0",
			},
		}}},
		{name: "factor exceeds commit total", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey:       "3",
				hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey: "2",
			},
		}}},
		{name: "missing upper bound", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey: "5"},
		}}},
		{name: "missing lower bound", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{hasContributorAbsenceFactorAtLeastTwo.UpperBoundKey: "6"},
		}}},
		{name: "non-numeric lower bound", findings: []finding.Finding{boundFinding(finding.OutcomeTrue, "five", "6")}},
		{name: "non-numeric upper bound", findings: []finding.Finding{boundFinding(finding.OutcomeTrue, "5", "six")}},
		{name: "zero lower bound", findings: []finding.Finding{boundFinding(finding.OutcomeNotAvailable, "0", "2")}},
		{name: "reversed bounds", findings: []finding.Finding{boundFinding(finding.OutcomeTrue, "6", "5")}},
		{name: "mixed exact factor and bounds", findings: []finding.Finding{{
			Probe: hasContributorAbsenceFactorAtLeastTwo.Probe, Outcome: finding.OutcomeTrue,
			Values: map[string]string{
				hasContributorAbsenceFactorAtLeastTwo.FactorKey:     "5",
				hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey: "5",
				hasContributorAbsenceFactorAtLeastTwo.UpperBoundKey: "6",
			},
		}}},
		{name: "contradictory true bounds", findings: []finding.Finding{boundFinding(finding.OutcomeTrue, "1", "2")}},
		{name: "contradictory false bounds", findings: []finding.Finding{boundFinding(finding.OutcomeFalse, "2", "3")}},
		{
			name:     "contradictory unavailable bounds",
			findings: []finding.Finding{boundFinding(finding.OutcomeNotAvailable, "5", "6")},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dl := scut.TestDetailLogger{}
			got := ContributorAbsFac(checknames.ContributorAbsFac, tt.findings, &dl)
			want := scut.TestReturn{Score: checker.InconclusiveResultScore, Error: sce.ErrScorecardInternal}
			scut.ValidateTestReturn(t, tt.name, &want, &got, &dl)
		})
	}
}
