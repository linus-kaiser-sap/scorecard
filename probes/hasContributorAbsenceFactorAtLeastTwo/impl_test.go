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
			name: "exactly half requires another author", counts: map[string]int{"alice": 5, "bob": 5},
			factor: "2", outcome: finding.OutcomeTrue,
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
			name: "factor three", counts: map[string]int{"a": 2, "b": 2, "c": 2, "d": 2},
			factor: "3", outcome: finding.OutcomeTrue,
		},
		{
			name: "factor four", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1},
			factor: "4", outcome: finding.OutcomeTrue,
		},
		{
			name: "factor five", counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1},
			factor: "5", outcome: finding.OutcomeTrue,
		},
		{
			name:   "factor above five is preserved",
			counts: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1, "j": 1},
			factor: "6", outcome: finding.OutcomeTrue,
		},
		{
			name: "bot authors count normally", counts: map[string]int{"dependabot[bot]": 6, "alice": 4},
			factor: "1", outcome: finding.OutcomeFalse,
		},
		{name: "missing authors", counts: map[string]int{"alice": 6}, unknown: 1, outcome: finding.OutcomeNotAvailable},
		{name: "only missing authors", unknown: 2, outcome: finding.OutcomeNotAvailable},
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
			var values map[string]string
			if tt.factor != "" {
				values = map[string]string{FactorKey: tt.factor}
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
