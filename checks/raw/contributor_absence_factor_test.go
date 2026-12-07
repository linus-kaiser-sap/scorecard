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
)

func TestContributorAbsFac(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		counts  map[string]int
		name    string
		commits []clients.Commit
		unknown int
	}{
		{name: "nil commits", counts: map[string]int{}},
		{name: "empty commits", commits: []clients.Commit{}, counts: map[string]int{}},
		{
			name: "Git author emails group repeated commits and keep aliases separate",
			commits: []clients.Commit{
				{SHA: "1", Author: clients.User{Login: "alice@example.com"}},
				{SHA: "2", Author: clients.User{Login: "alice@example.com"}},
				{SHA: "3", Author: clients.User{Login: "alice@work.example.com"}},
				{SHA: "4", Committer: clients.User{Login: "merger@example.com"}},
			},
			counts:  map[string]int{"alice@example.com": 2, "alice@work.example.com": 1},
			unknown: 1,
		},
		{
			name: "authors remain separate from committers and PR authors",
			commits: []clients.Commit{
				{SHA: "1", Author: clients.User{Login: "alice"}, Committer: clients.User{Login: "merger"}},
				{SHA: "2", Author: clients.User{Login: "bob"}, Committer: clients.User{Login: "merger"}},
				{SHA: "3", Author: clients.User{Login: "alice"}, Committer: clients.User{Login: "github"}},
				{SHA: "4", Author: clients.User{Login: "dependabot[bot]", IsBot: true}},
				{SHA: "5", Committer: clients.User{Login: "merger"}, AssociatedMergeRequest: clients.PullRequest{
					Author: clients.User{Login: "pr-author"},
				}},
				{SHA: "6"},
			},
			counts:  map[string]int{"alice": 2, "bob": 1, "dependabot[bot]": 1},
			unknown: 2,
		},
		{
			name:    "only unknown authors",
			commits: []clients.Commit{{SHA: "1"}, {SHA: "2"}},
			counts:  map[string]int{},
			unknown: 2,
		},
		{
			name:    "bot flag does not affect attribution",
			commits: []clients.Commit{{Author: clients.User{IsBot: true}}, {Author: clients.User{Login: "bot", IsBot: true}}},
			counts:  map[string]int{"bot": 1},
			unknown: 1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
			repo.EXPECT().ListCommits().Return(tt.commits, nil)
			got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
			if err != nil {
				t.Fatalf("ContributorAbsFac: %v", err)
			}
			want := checker.ContributorAbsFacData{
				DefaultBranchCommits: tt.commits,
				AuthorCommitCounts:   tt.counts,
				UnattributedCommits:  tt.unknown,
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("attribution mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestContributorAbsFacError(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("commit history unavailable")
	repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
	repo.EXPECT().ListCommits().Return([]clients.Commit{{Author: clients.User{Login: "alice"}}}, wantErr)
	got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want wrapped %v", err, wantErr)
	}
	if diff := cmp.Diff(checker.ContributorAbsFacData{}, got); diff != "" {
		t.Errorf("failed collection returned partial data (-want +got):\n%s", diff)
	}
}
