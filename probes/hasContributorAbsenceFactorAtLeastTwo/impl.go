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
	"embed"
	"fmt"
	"slices"
	"strconv"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/internal/checknames"
	"github.com/ossf/scorecard/v5/internal/probes"
	"github.com/ossf/scorecard/v5/probes/internal/utils/uerror"
)

//go:embed *.yml
var fs embed.FS

const (
	Probe     = "hasContributorAbsenceFactorAtLeastTwo"
	FactorKey = "contributorAbsenceFactor"
)

func init() {
	probes.MustRegister(Probe, Run, []checknames.CheckName{checknames.ContributorAbsFac})
}

func Run(raw *checker.RawResults) ([]finding.Finding, string, error) {
	if raw == nil {
		return nil, "", fmt.Errorf("%w: raw", uerror.ErrNil)
	}
	r := raw.ContributorAbsFacResults
	factor := 0
	outcome := finding.OutcomeNotAvailable
	message := "No attributed commits are available to calculate the contributor absence factor."
	if r.UnattributedCommits > 0 {
		message = "The contributor absence factor is unavailable because some commits have no author identity."
	} else {
		factor = calculateFactor(r.AuthorCommitCounts)
		if factor > 0 {
			outcome = finding.OutcomeFalse
			if factor >= 2 {
				outcome = finding.OutcomeTrue
			}
			message = fmt.Sprintf("The contributor absence factor is %d in the collected commits.", factor)
		}
	}
	f, err := finding.NewWith(fs, Probe, message, nil, outcome)
	if err != nil {
		return nil, Probe, fmt.Errorf("create finding: %w", err)
	}
	if factor > 0 {
		f = f.WithValue(FactorKey, strconv.Itoa(factor))
	}
	return []finding.Finding{*f}, Probe, nil
}

// calculateFactor returns the smallest number of authors whose combined commits
// account for more than half of the collected contributions.
func calculateFactor(authorCommitCounts map[string]int) int {
	counts := make([]int, 0, len(authorCommitCounts))
	total := 0
	for _, count := range authorCommitCounts {
		counts = append(counts, count)
		total += count
	}
	slices.Sort(counts)
	covered := 0
	for i := len(counts) - 1; i >= 0; i-- {
		covered += counts[i]
		if covered > total/2 {
			return len(counts) - i
		}
	}
	return 0
}
