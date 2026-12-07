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
	Probe                 = "hasContributorAbsenceFactorAtLeastTwo"
	FactorKey             = "contributorAbsenceFactor"
	LowerBoundKey         = "contributorAbsenceFactorLowerBound"
	UpperBoundKey         = "contributorAbsenceFactorUpperBound"
	TotalCommitsKey       = "totalCommitsChecked"
	ContributionSourceKey = "contributionSource"
	CommitSampleSource    = "commit-sample"
	maxContributorsShown  = 5
)

func init() {
	probes.MustRegister(Probe, Run, []checknames.CheckName{checknames.ContributorAbsFac})
}

func Run(raw *checker.RawResults) ([]finding.Finding, string, error) {
	if raw == nil {
		return nil, "", fmt.Errorf("%w: raw", uerror.ErrNil)
	}
	r := raw.ContributorAbsFacResults
	factor := calculateFactor(r.AuthorCommitCounts, r.UnattributedCommits)
	outcome := finding.OutcomeNotAvailable
	if factor >= 2 {
		outcome = finding.OutcomeTrue
	} else if factor == 1 {
		outcome = finding.OutcomeFalse
	}
	message, total := contributionSummary(r.AuthorCommitCounts, r.UnattributedCommits)
	if r.UsesCommitSample {
		message = "GitHub contributor API size limit; using a --commit-depth sample. " + message
	}
	f, err := finding.NewWith(fs, Probe, message, nil, outcome)
	if err != nil {
		return nil, Probe, fmt.Errorf("create finding: %w", err)
	}
	f = f.WithValue(TotalCommitsKey, strconv.Itoa(total))
	if r.UsesCommitSample {
		f = f.WithValue(ContributionSourceKey, CommitSampleSource)
	}
	if factor > 0 {
		f = f.WithValue(FactorKey, strconv.Itoa(factor))
	}
	return []finding.Finding{*f}, Probe, nil
}

func contributionSummary(authorCommitCounts map[string]int, unattributed int) (string, int) {
	type contributor struct {
		name           string
		count          int
		isUnattributed bool
	}
	authors := make([]contributor, 0, len(authorCommitCounts)+1)
	total := unattributed
	for author, count := range authorCommitCounts {
		authors = append(authors, contributor{name: author, count: count})
		total += count
	}
	if unattributed > 0 {
		authors = append(authors, contributor{name: "total unattributed", count: unattributed, isUnattributed: true})
	}
	if total == 0 {
		return "No commits checked", total
	}
	unit := "commits"
	if total == 1 {
		unit = "commit"
	}
	// Stable sorting keeps an identified author before the unattributed entry
	// when both have the same name and count.
	slices.SortStableFunc(authors, func(a, b contributor) int {
		if order := cmp.Compare(b.count, a.count); order != 0 {
			return order
		}
		return strings.Compare(a.name, b.name)
	})
	contributors := make([]string, 0, min(len(authors), maxContributorsShown))
	covered := 0
	for _, author := range authors {
		if covered >= total-total/2 || len(contributors) == maxContributorsShown {
			break
		}
		if author.isUnattributed {
			contributors = append(contributors, fmt.Sprintf("total unattributed: %d", author.count))
		} else {
			contributors = append(contributors, fmt.Sprintf("%s (%d)", author.name, author.count))
		}
		covered += author.count
	}
	verb := "make up"
	if len(contributors) == 1 {
		verb = "makes up"
	}
	message := fmt.Sprintf("%s %s %d of %d %s", strings.Join(contributors, ", "), verb, covered, total, unit)
	if covered < total-total/2 && len(contributors) < len(authors) {
		message += fmt.Sprintf("; only the top %d contributors are shown", maxContributorsShown)
	}
	return message, total
}

// calculateFactor treats unattributed commits as one separate author to give
// the lowest possible factor without assigning them to an identified author.
func calculateFactor(authorCommitCounts map[string]int, unattributed int) int {
	counts := make([]int, 0, len(authorCommitCounts)+1)
	total := unattributed
	for _, count := range authorCommitCounts {
		counts = append(counts, count)
		total += count
	}
	if total == 0 {
		return 0
	}
	if unattributed > 0 {
		counts = append(counts, unattributed)
	}
	slices.Sort(counts)
	factor, covered := 0, 0
	for i := len(counts) - 1; i >= 0; i-- {
		factor++
		covered += counts[i]
		if covered >= total-total/2 {
			return factor
		}
	}
	return factor
}
