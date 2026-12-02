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
	"testing"

	"github.com/ossf/scorecard/v5/checker"
	sce "github.com/ossf/scorecard/v5/errors"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/internal/checknames"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
	scut "github.com/ossf/scorecard/v5/utests"
)

func factorFinding(outcome finding.Outcome, factor string) finding.Finding {
	return finding.Finding{
		Probe:   hasContributorAbsenceFactorAtLeastTwo.Probe,
		Outcome: outcome,
		Values:  map[string]string{hasContributorAbsenceFactorAtLeastTwo.FactorKey: factor},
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
	want := scut.TestReturn{Score: checker.InconclusiveResultScore, NumberOfDebug: 1}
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
