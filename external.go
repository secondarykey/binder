package binder

import (
	"binder/fs"
	"binder/log"
)

// externalCommitLimit は知らせに並べる記録の数の上限（件数は全部数える）。
const externalCommitLimit = 20

// ExternalReport は、開いたときに見つけた外部の変更（_docs/ai-editing.md の穴 3）。
// 外部のツール（binder-organize スキル等）でバインダーを編集した後に、開いた時点で知らせる。
type ExternalReport struct {
	// Commits は前に Binder が閉じたあとの HEAD の動き。比べる相手が無ければ nil
	Commits *fs.ExternalCommits
	// Unrecorded は、記録されていなかったので開いたときに記録した db/*.csv・binder.json
	Unrecorded []string
	// Crashed は、前に開いていた Binder が正しく閉じなかった（落ちる前の Binder 自身の記録も Commits に入る）
	Crashed bool
}

// Found は知らせることがあるか。
func (r *ExternalReport) Found() bool {
	if r == nil {
		return false
	}
	return r.Commits.Changed() || len(r.Unrecorded) > 0
}

// checkExternal は、開いたときに外部の変更を確かめる。Load() が、印を立てた直後・Doctor より前に呼ぶ。
//
//  1. 前に Binder が閉じたときの HEAD（.git/binder-last.json）から今の HEAD までの記録を集める
//  2. 記録されていない db/*.csv・binder.json を、システム署名で記録する
//     （放っておくと、次にユーザがノートを作ったときの記録に黙って混ざる）
//
// start は印を立てたときの様子（fs.TakeOpenStart）。nil なら、このプロセスがすでに印を持っていた
// （閉じて開き直す操作の間）ので、HEAD の動きは Binder 自身のもの。何もしない。
// 確かめるのに失敗しても、開くのは続ける。
func checkExternal(start *fs.OpenStart, bfs *fs.FileSystem) *ExternalReport {

	if start == nil {
		return nil
	}

	rep := &ExternalReport{}
	// 正しく閉じれば binder-open.json は消える。tool があれば外部のツールが落ちたもので、Binder の記録ではない
	if start.Stale != nil && start.Stale.Tool == "" {
		rep.Crashed = true
	}

	if start.Last != nil {
		commits, err := bfs.CommitsSince(start.Last, externalCommitLimit)
		if err != nil {
			log.Warnf("外部の記録を確かめられません:\n%+v", err)
		} else {
			rep.Commits = commits
		}
	}

	files, err := bfs.CommitUnrecordedTables()
	if err != nil {
		log.Warnf("記録されていないテーブルを記録できません:\n%+v", err)
	} else if len(files) > 0 {
		log.Noticef("記録されていないテーブルを記録しました: %v", files)
		rep.Unrecorded = files
	}

	if !rep.Found() {
		return nil
	}
	return rep
}

// TakeExternalReport は Load() 時に見つけた外部の変更を返し、持っていた報告を消す。
// 無かった・取り出し済みなら nil。
func (b *Binder) TakeExternalReport() *ExternalReport {
	if b == nil {
		return nil
	}
	rep := b.externalReport
	b.externalReport = nil
	return rep
}
