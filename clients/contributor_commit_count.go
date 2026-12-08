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

package clients

// ContributorCommitCount is a host's aggregate commit count for one contributor.
// Login identifies a linked hosting account; Email identifies an unlinked author.
// These counts cover repository history rather than a configured commit sample.
type ContributorCommitCount struct {
	Login   string
	Email   string
	Commits int
}

// ContributorCommitSummary pairs the leading contributor counts with the
// default branch's complete commit count. Truncated means more contributors exist.
type ContributorCommitSummary struct {
	Contributors []ContributorCommitCount
	TotalCommits int
	Truncated    bool
}

// ContributorCommitCounter is implemented by clients with historical contributor counts.
type ContributorCommitCounter interface {
	GetContributorCommitSummary() (ContributorCommitSummary, error)
}
