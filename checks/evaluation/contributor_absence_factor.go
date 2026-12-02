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
	"fmt"
	"strconv"

	"github.com/ossf/scorecard/v5/checker"
	sce "github.com/ossf/scorecard/v5/errors"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
)

// ContributorAbsFac applies the score policy for Contributor-Absence-Factor.
func ContributorAbsFac(name string, findings []finding.Finding, dl checker.DetailLogger) checker.CheckResult {
	expectedProbes := []string{hasContributorAbsenceFactorAtLeastTwo.Probe}
	if !finding.UniqueProbesEqual(findings, expectedProbes) || len(findings) != 1 {
		return checker.CreateRuntimeErrorResult(name, sce.WithMessage(sce.ErrScorecardInternal, "invalid probe results"))
	}
	f := &findings[0]
	switch f.Outcome {
	case finding.OutcomeNotAvailable:
		checker.LogFinding(dl, f, checker.DetailDebug)
		return checker.CreateInconclusiveResult(name, f.Message)
	case finding.OutcomeTrue, finding.OutcomeFalse:
	default:
		return checker.CreateRuntimeErrorResult(name, sce.WithMessage(sce.ErrScorecardInternal, "invalid probe outcome"))
	}
	factor, err := strconv.Atoi(f.Values[hasContributorAbsenceFactorAtLeastTwo.FactorKey])
	if err != nil || factor < 1 || (f.Outcome == finding.OutcomeTrue) != (factor >= 2) {
		e := sce.WithMessage(sce.ErrScorecardInternal, "invalid contributor absence factor")
		return checker.CreateRuntimeErrorResult(name, e)
	}
	score := checker.MaxResultScore
	switch factor {
	case 1:
		score = 0
	case 2:
		score = 1
	case 3:
		score = 4
	case 4:
		score = 8
	}
	level := checker.DetailWarn
	if score == checker.MaxResultScore {
		level = checker.DetailInfo
	}
	checker.LogFinding(dl, f, level)
	return checker.CreateResultWithScore(name, fmt.Sprintf("contributor absence factor is %d", factor), score)
}
