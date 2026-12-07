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
        counts map[string]int
        name string
        commits []clients.Commit
        unknown int
    }{
        {name: "nil sample", counts: map[string]int{}},
        {name: "empty sample", commits: []clients.Commit{}, counts: map[string]int{}},
        {
            name: "Git author emails group repeated commits and keep aliases separate",
            commits: []clients.Commit{
                {Author: clients.User{Login: "alice@example.com"}},
                {Author: clients.User{Login: "alice@example.com"}},
                {Author: clients.User{Login: "alice@work.example.com"}},
                {Author: clients.User{Login: "bot@example.com", IsBot: true}},
                {Committer: clients.User{Login: "merger"}},
            },
            counts: map[string]int{"alice@example.com": 2, "alice@work.example.com": 1, "bot@example.com": 1},
            unknown: 1,
        },
    } {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()
            repo := &scut.ContributorCommitCounter{
                Sample: tt.commits,
                Err: errors.New("aggregate accounts must not be requested"),
                Counts: []clients.ContributorCommitCount{{Login: "account", Commits: 9999}},
            }
            got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
            if err != nil { t.Fatal(err) }
            want := checker.ContributorAbsFacData{
                DefaultBranchCommits: tt.commits,
                AuthorCommitCounts: tt.counts, UnattributedCommits: tt.unknown, UsesCommitSample: true,
            }
            if diff := cmp.Diff(want, got); diff != "" {
                t.Errorf("email attribution mismatch (-want +got):\n%s", diff)
            }
        })
    }
}

func TestContributorAbsFacError(t *testing.T) {
    t.Parallel()
    wantErr := errors.New("sample unavailable")
    repo := &scut.ContributorCommitCounter{
        Sample: []clients.Commit{{Author: clients.User{Login: "alice@example.com"}}}, SampleErr: wantErr,
    }
    got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
    if !errors.Is(err, wantErr) { t.Errorf("error = %v, want wrapped %v", err, wantErr) }
    if diff := cmp.Diff(checker.ContributorAbsFacData{}, got); diff != "" {
        t.Errorf("failed collection returned partial data (-want +got):\n%s", diff)
    }
}

func TestContributorAbsFacCommitClient(t *testing.T) {
    t.Parallel()
    repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
    repo.EXPECT().ListCommits().Return([]clients.Commit{{Author: clients.User{Login: "git-author@example.com"}}}, nil)
    got, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
    if err != nil { t.Fatal(err) }
    if got.AuthorCommitCounts["git-author@example.com"] != 1 || !got.UsesCommitSample {
        t.Errorf("unexpected commit-client email attribution: %+v", got)
    }
}

func TestContributorAbsFacUnsupportedClient(t *testing.T) {
    t.Parallel()
    repo := mockrepo.NewMockRepoClient(gomock.NewController(t))
    repo.EXPECT().ListCommits().Return(nil, clients.ErrUnsupportedFeature)
    _, err := ContributorAbsFac(&checker.CheckRequest{RepoClient: repo})
    if !errors.Is(err, clients.ErrUnsupportedFeature) { t.Errorf("error = %v, want unsupported", err) }
}
