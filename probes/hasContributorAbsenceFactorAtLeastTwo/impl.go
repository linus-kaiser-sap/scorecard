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
	"cmp"
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/finding"
	"github.com/ossf/scorecard/v5/internal/checknames"
	"github.com/ossf/scorecard/v5/internal/probes"
	"github.com/ossf/scorecard/v5/probes/internal/utils/uerror"
)

//go:embed *.yml
var fs embed.FS

const (
	Probe                = "hasContributorAbsenceFactorAtLeastTwo"
	FactorKey            = "contributorAbsenceFactor"
	LowerBoundKey        = "contributorAbsenceFactorLowerBound"
	UpperBoundKey        = "contributorAbsenceFactorUpperBound"
	TotalCommitsKey      = "totalCommitsChecked"
	maxContributorsShown = 5
)

func init() {
	probes.MustRegister(Probe, Run, []checknames.CheckName{checknames.ContributorAbsFac})
}

func Run(raw *checker.RawResults) ([]finding.Finding, string, error) {
	if raw == nil {
		return nil, "", fmt.Errorf("%w: raw", uerror.ErrNil)
	}
	r := raw.ContributorAbsFacResults
	lower, upper := calculateFactorBounds(r.AuthorCommitCounts, r.UnattributedCommits)
	outcome := finding.OutcomeNotAvailable
	if lower >= 2 {
		outcome = finding.OutcomeTrue
	} else if upper == 1 {
		outcome = finding.OutcomeFalse
	}
	message, total := contributionSummary(r.AuthorCommitCounts, r.UnattributedCommits)
	f, err := finding.NewWith(fs, Probe, message, nil, outcome)
	if err != nil {
		return nil, Probe, fmt.Errorf("create finding: %w", err)
	}
	f = f.WithValue(TotalCommitsKey, strconv.Itoa(total))
	if lower > 0 {
		if lower == upper {
			f = f.WithValue(FactorKey, strconv.Itoa(lower))
		} else {
			f = f.WithValue(LowerBoundKey, strconv.Itoa(lower)).WithValue(UpperBoundKey, strconv.Itoa(upper))
		}
	}
	return []finding.Finding{*f}, Probe, nil
}

func contributionSummary(authorCommitCounts map[string]int, unattributed int) (string, int) {
	authors := make([]string, 0, len(authorCommitCounts))
	total := unattributed
	for author, count := range authorCommitCounts {
		authors = append(authors, author)
		total += count
	}
	if total == 0 {
		return "No commits checked", total
	}
	unit := "commits"
	if total == 1 {
		unit = "commit"
	}
	if len(authors) == 0 {
		return fmt.Sprintf("No contributors could be identified; %d unattributed %s checked", unattributed, unit), total
	}
	slices.SortFunc(authors, func(a, b string) int {
		if order := cmp.Compare(authorCommitCounts[b], authorCommitCounts[a]); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	contributors := make([]string, 0, min(len(authors), maxContributorsShown))
	covered := 0
	for _, author := range authors {
		if covered > total/2 || len(contributors) == maxContributorsShown {
			break
		}
		contributors = append(contributors, fmt.Sprintf("%s (%d)", author, authorCommitCounts[author]))
		covered += authorCommitCounts[author]
	}
	verb := "make up"
	if len(contributors) == 1 {
		verb = "makes up"
	}
	message := fmt.Sprintf("%s %s %d of %d %s", strings.Join(contributors, ", "), verb, covered, total, unit)
	if covered <= total/2 && len(contributors) < len(authors) {
		message += fmt.Sprintf("; only the top %d contributors are shown", maxContributorsShown)
	}
	if unattributed > 0 {
		message += fmt.Sprintf("; unattributed: %d", unattributed)
	}
	return message, total
}

// calculateFactorBounds includes unattributed commits in the total and bounds
// the factor across every possible assignment of those commits to authors.
func calculateFactorBounds(authorCommitCounts map[string]int, unattributed int) (int, int) {
	counts := make([]int, 0, len(authorCommitCounts))
	total := unattributed
	for _, count := range authorCommitCounts {
		counts = append(counts, count)
		total += count
	}
	if total == 0 {
		return 0, 0
	}
	slices.Sort(counts)
	// Concentrating all unknown commits in the largest known author minimizes
	// the factor. If there are no known authors, they can all belong to one.
	lower, covered := 0, unattributed
	for i := len(counts) - 1; i >= 0; i-- {
		lower++
		covered += counts[i]
		if covered > total/2 {
			break
		}
	}
	if lower == 0 {
		lower = 1
	}
	// Giving each unknown commit its own author maximizes the factor. These
	// authors each have one commit, so they follow the known positive counts.
	upper := 0
	covered = 0
	for i := len(counts) - 1; i >= 0; i-- {
		upper++
		covered += counts[i]
		if covered > total/2 {
			return lower, upper
		}
	}
	return lower, upper + total/2 - covered + 1
}
