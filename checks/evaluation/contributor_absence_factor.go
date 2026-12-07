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
	"strings"

	"github.com/ossf/scorecard/v5/checker"
	sce "github.com/ossf/scorecard/v5/errors"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/probes/hasContributorAbsenceFactorAtLeastTwo"
)

// ContributorAbsFac applies the score policy for Contributor-Absence-Factor.
func ContributorAbsFac(name string, findings []finding.Finding, dl checker.DetailLogger) checker.CheckResult {
	if len(findings) != 1 || findings[0].Probe != hasContributorAbsenceFactorAtLeastTwo.Probe {
		return checker.CreateRuntimeErrorResult(name, sce.WithMessage(sce.ErrScorecardInternal, "invalid probe results"))
	}
	f := &findings[0]
	source, hasSource := f.Values[hasContributorAbsenceFactorAtLeastTwo.ContributionSourceKey]
	sampled := source == hasContributorAbsenceFactorAtLeastTwo.CommitSampleSource
	if hasSource && !sampled {
		err := sce.WithMessage(sce.ErrScorecardInternal, "invalid contribution source")
		return checker.CreateRuntimeErrorResult(name, err)
	}
	switch f.Outcome {
	case finding.OutcomeTrue, finding.OutcomeFalse, finding.OutcomeNotAvailable:
	default:
		return checker.CreateRuntimeErrorResult(name, sce.WithMessage(sce.ErrScorecardInternal, "invalid probe outcome"))
	}
	totalValue, hasTotal := f.Values[hasContributorAbsenceFactorAtLeastTwo.TotalCommitsKey]
	total := 0
	if hasTotal {
		var err error
		total, err = strconv.Atoi(totalValue)
		if err != nil || total < 0 {
			return checker.CreateRuntimeErrorResult(name, sce.WithMessage(sce.ErrScorecardInternal, "invalid commit count"))
		}
	}
	valueCount := len(f.Values)
	if sampled {
		valueCount--
	}
	if f.Outcome == finding.OutcomeNotAvailable &&
		(valueCount == 0 || (hasTotal && valueCount == 1 && total == 0)) {
		checker.LogFinding(dl, f, checker.DetailWarn)
		return checker.CreateInconclusiveResult(name, f.Message)
	}
	lower, upper, valid := contributorAbsenceFactorBounds(f.Values)
	expectedOutcome := finding.OutcomeNotAvailable
	if lower >= 2 {
		expectedOutcome = finding.OutcomeTrue
	} else if upper == 1 {
		expectedOutcome = finding.OutcomeFalse
	}
	if !valid || f.Outcome != expectedOutcome || (hasTotal && (total == 0 || upper > total)) {
		e := sce.WithMessage(sce.ErrScorecardInternal, "invalid contributor absence factor")
		return checker.CreateRuntimeErrorResult(name, e)
	}
	reason := contributorAbsenceReason(lower, upper, total, hasTotal)
	if sampled {
		reason = strings.ReplaceAll(reason, " historical ", " sampled ") +
			"; GitHub contributor API size limit, using --commit-depth sample"
	}
	score := contributorAbsenceFactorScore(lower)
	// Scores increase monotonically, so equal endpoint scores cover every
	// possible factor between the bounds.
	if score != contributorAbsenceFactorScore(upper) {
		checker.LogFinding(dl, f, checker.DetailWarn)
		return checker.CreateInconclusiveResult(name, reason+"; missing author identities could change the score")
	}
	level := checker.DetailWarn
	if score == checker.MaxResultScore {
		level = checker.DetailInfo
	}
	checker.LogFinding(dl, f, level)
	return checker.CreateResultWithScore(name, reason, score)
}

func contributorAbsenceReason(lower, upper, total int, hasTotal bool) string {
	if !hasTotal {
		if lower == upper {
			return fmt.Sprintf("contributor absence factor is %d", lower)
		}
		return fmt.Sprintf("contributor absence factor is between %d and %d", lower, upper)
	}
	unit := "commits"
	if total == 1 {
		unit = "commit"
	}
	if lower != upper {
		return fmt.Sprintf("Between %d and %d contributors account for at least 50%% of %d historical %s",
			lower, upper, total, unit)
	}
	if lower == 1 {
		return fmt.Sprintf("1 contributor is responsible for at least 50%% of %d historical %s", total, unit)
	}
	return fmt.Sprintf("%d contributors are responsible for at least 50%% of %d historical %s", lower, total, unit)
}

func contributorAbsenceFactorBounds(values map[string]string) (int, int, bool) {
	lowerValue, hasLower := values[hasContributorAbsenceFactorAtLeastTwo.LowerBoundKey]
	upperValue, hasUpper := values[hasContributorAbsenceFactorAtLeastTwo.UpperBoundKey]
	if value, exact := values[hasContributorAbsenceFactorAtLeastTwo.FactorKey]; exact {
		factor, err := strconv.Atoi(value)
		return factor, factor, err == nil && factor >= 1 && !hasLower && !hasUpper
	}
	lower, lowerErr := strconv.Atoi(lowerValue)
	upper, upperErr := strconv.Atoi(upperValue)
	valid := hasLower && hasUpper && lowerErr == nil && upperErr == nil && lower >= 1 && upper >= lower
	return lower, upper, valid
}

func contributorAbsenceFactorScore(factor int) int {
	switch factor {
	case 1:
		return 0
	case 2:
		return 1
	case 3:
		return 4
	case 4:
		return 8
	default:
		return checker.MaxResultScore
	}
}
