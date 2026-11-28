package api

import (
	"binder"
	"binder/fs"
	"testing"
	"time"
)

// 外部の変更を画面向けにする（ブランチの名前が変わったのも巻き戻しと同じに見せる・メッセージの末尾の改行を落とす）
func TestExternalReportJSON(t *testing.T) {
	if got := externalReport(nil); got != nil {
		t.Errorf("nil: %+v", got)
	}
	if got := externalReport(&binder.ExternalReport{Commits: &fs.ExternalCommits{}}); got != nil {
		t.Errorf("何も無い: %+v", got)
	}

	when := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	got := externalReport(&binder.ExternalReport{
		Commits: &fs.ExternalCommits{
			Count:   3,
			Commits: []*fs.ExternalCommit{{Hash: "h", Message: "ノート整理\n\n- 統合\n", Author: "agent", When: when}},
		},
		Unrecorded: []string{"db/notes.csv"},
		Crashed:    true,
	})
	if got == nil || got.Count != 3 || len(got.Commits) != 1 || !got.Crashed || len(got.Unrecorded) != 1 {
		t.Fatalf("got %+v", got)
	}
	if c := got.Commits[0]; c.Message != "ノート整理\n\n- 統合" || c.Author != "agent" || c.When != "2026-11-26T10:00:00Z" {
		t.Errorf("commit = %+v", c)
	}

	branch := externalReport(&binder.ExternalReport{Commits: &fs.ExternalCommits{BranchChanged: true}})
	if branch == nil || !branch.Rewound {
		t.Errorf("ブランチの名前が変わった: %+v", branch)
	}
}
