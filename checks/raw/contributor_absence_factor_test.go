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

package raw

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.uber.org/mock/gomock"

	"github.com/ossf/scorecard/v5/checker"
	"github.com/ossf/scorecard/v5/clients"
	mockrepo "github.com/ossf/scorecard/v5/clients/mockclients"
	scut "github.com/ossf/scorecard/v5/utests"
)

func TestContributorAbsFac(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		counts       map[string]int
		name         string
		contributors []clients.ContributorCommitCount
		unknown      int
	}{
		{name: "nil counts", counts: map[string]int{}},
		{name: "empty counts", contributors: []clients.ContributorCommitCount{}, counts: map[string]int{}},
		{
			name: "linked and unlinked authors count with their aggregate totals",
			contributors: []clients.ContributorCommitCount{
				{Login: "alice", Email: "alice@example.com", Commits: 200},
				{Email: "unlinked@example.com", Commits: 150},
				{Email: "unlinked@example.com", Commits: 50},
				{Email: "alias@example.com", Commits: 10},
				{Login: "dependabot[bot]", Commits: 5},
				{Commits: 8},
				{Commits: 2},
				{Email: "unused@example.com", Commits: 0},
			},
			counts:  map[string]int{"alice": 200, "unlinked@example.com": 200, "alias@example.com": 10, "dependabot[bot]": 5},
			unknown: 10,
		},
		{
			name: "unattributed counts", contributors: []clients.ContributorCommitCount{{Commits: 12}},
			counts: map[string]int{}, unknown: 12,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := &scut.ContributorCommitCounter{Counts: tt.contributors}
			got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
			if err != nil {
				t.Fatal(err)
			}
			want := checker.ContributorAbsFacData{
				ContributorCommitCounts: tt.contributors,
				AuthorCommitCounts:      tt.counts, UnattributedCommits: tt.unknown,
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("attribution mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestContributorAbsFacError(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("contributor counts unavailable")
	repo := &scut.ContributorCommitCounter{
		Counts: []clients.ContributorCommitCount{{Login: "alice", Commits: 500}}, Err: wantErr,
	}
	got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want wrapped %v", err, wantErr)
	}
	if diff := cmp.Diff(checker.ContributorAbsFacData{}, got); diff != "" {
		t.Errorf("failed collection returned partial data (-want +got):\n%s", diff)
	}
}

func TestContributorAbsFacUnsupportedClient(t *testing.T) {
	t.Parallel()
	repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
	_, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if !errors.Is(err, clients.ErrUnsupportedFeature) {
		t.Errorf("error = %v, want unsupported without falling back to commit history", err)
	}
}

func TestContributorAbsFacNegativeCount(t *testing.T) {
	t.Parallel()
	repo := &scut.ContributorCommitCounter{Counts: []clients.ContributorCommitCount{{Login: "alice", Commits: -1}}}
	got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if err == nil {
		t.Error("negative counts must fail")
	}
	if diff := cmp.Diff(checker.ContributorAbsFacData{}, got); diff != "" {
		t.Errorf("failed collection returned partial data (-want +got):\n%s", diff)
	}
}

func TestContributorAbsFacSampleFallback(t *testing.T) {
	t.Parallel()
	commits := []clients.Commit{
		{Author: clients.User{Login: "alice@example.com"}},
		{Author: clients.User{Login: "bob@example.com"}},
		{Author: clients.User{Login: "alice@example.com"}},
		{Committer: clients.User{Login: "merger"}},
	}
	repo := &scut.ContributorCommitCounter{Err: clients.ErrContributorCountsTooLarge, Sample: commits}
	got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if err != nil {
		t.Fatal(err)
	}
	if !got.UsesCommitSample || repo.SampleCalls != 1 || got.UnattributedCommits != 1 {
		t.Errorf("unexpected fallback data: %+v, calls=%d", got, repo.SampleCalls)
	}
	if diff := cmp.Diff(map[string]int{"alice@example.com": 2, "bob@example.com": 1}, got.AuthorCommitCounts); diff != "" {
		t.Errorf("sample attribution mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(commits, got.DefaultBranchCommits); diff != "" {
		t.Errorf("sample evidence mismatch (-want +got):\n%s", diff)
	}
}

func TestContributorAbsFacSampleFailure(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("sample failed")
	repo := &scut.ContributorCommitCounter{Err: clients.ErrContributorCountsTooLarge, SampleErr: wantErr}
	got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if !errors.Is(err, wantErr) {
		t.Errorf("got %v, want wrapped sampling error", err)
	}
	if diff := cmp.Diff(checker.ContributorAbsFacData{}, got); diff != "" {
		t.Errorf("partial results returned on sampling failure (-want +got):\n%s", diff)
	}
}
