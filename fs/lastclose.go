package fs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"golang.org/x/xerrors"
)

// 外部の変更の知らせ（_docs/ai-editing.md の穴 3）。
//
// Binder が「開いている」印を下ろすとき（ReleaseOpen の最後の 1 つ）に、そのときのブランチと HEAD を
// .git/binder-last.json に残す。印を下ろすのは、閉じたとき・バインダーを開かずに書く操作のあと・
// 閉じて開き直す操作のあと。どれも Binder 自身が HEAD を動かす操作なので、次に開いたときに
// 今の HEAD と比べると、Binder の知らない動き（外部のツールでの記録・巻き戻し）だけが残る。
//
// .git/ に置くのは、記録・複製・git status のどれにも出ず、フォルダと一緒に動くため。

// LastCloseName は .git/ の中に置く、前に Binder が印を下ろしたときの様子。
const LastCloseName = "binder-last.json"

// LastClose は binder-last.json の中身。
type LastClose struct {
	Branch   string    `json:"branch"` // 短い名前。HEAD がブランチを指していなければ空
	Head     string    `json:"head"`
	ClosedAt time.Time `json:"closedAt"`
}

// ReadLastClose は dir の binder-last.json を読む。無ければ nil。
func ReadLastClose(dir string) (*LastClose, error) {
	p := filepath.Join(dir, git.GitDirName, LastCloseName)
	buf, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, xerrors.Errorf("os.ReadFile(%s) error: %w", p, err)
	}
	var last LastClose
	if err := json.Unmarshal(buf, &last); err != nil {
		return nil, xerrors.Errorf("json.Unmarshal(%s) error: %w", p, err)
	}
	return &last, nil
}

// writeLastClose は gitDir（.git）のリポジトリの今のブランチと HEAD を binder-last.json に書く。
// HEAD が無い（記録が 1 つも無い）ときは書かない。
func writeLastClose(gitDir string) error {
	repo, err := git.PlainOpen(filepath.Dir(gitDir))
	if err != nil {
		return xerrors.Errorf("git.PlainOpen() error: %w", err)
	}
	head, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			return nil
		}
		return xerrors.Errorf("Head() error: %w", err)
	}
	last := LastClose{Head: head.Hash().String(), ClosedAt: time.Now()}
	if head.Name().IsBranch() {
		last.Branch = head.Name().Short()
	}
	buf, err := json.MarshalIndent(last, "", "  ")
	if err != nil {
		return xerrors.Errorf("json.MarshalIndent() error: %w", err)
	}
	p := filepath.Join(gitDir, LastCloseName)
	if err := os.WriteFile(p, buf, 0644); err != nil {
		return xerrors.Errorf("os.WriteFile(%s) error: %w", p, err)
	}
	return nil
}

// ExternalCommit は、前に Binder が閉じたあとに増えた記録の 1 つ。
type ExternalCommit struct {
	Hash    string
	Message string
	Author  string
	When    time.Time
}

// ExternalCommits は、前に Binder が閉じたあとの HEAD の動き。
type ExternalCommits struct {
	// Commits は増えた記録（新しい順・最大 limit 件）
	Commits []*ExternalCommit
	// Count は増えた記録の全件数
	Count int
	// Rewound は、前の HEAD が今の HEAD の祖先ではない（ブランチの切り替え・巻き戻し・前の HEAD が見つからない）。
	// このときは Commits / Count を数えない
	Rewound bool
	// BranchChanged は、前に閉じたときとブランチの名前が違う
	BranchChanged bool
}

// Changed は知らせることがあるか。
func (e *ExternalCommits) Changed() bool {
	return e != nil && (e.Count > 0 || e.Rewound || e.BranchChanged)
}

// CommitsSince は、last（前に Binder が閉じたときの様子）から今の HEAD までの記録を返す。
// システム署名（Binder 自身の自動の記録。移行など）は数えない。
func (f *FileSystem) CommitsSince(last *LastClose, limit int) (*ExternalCommits, error) {

	rtn := &ExternalCommits{}
	if last == nil || last.Head == "" {
		return rtn, nil
	}

	ref, err := f.repo.Head()
	if err != nil {
		return nil, xerrors.Errorf("Head() error: %w", err)
	}
	if last.Branch != "" && ref.Name().IsBranch() && ref.Name().Short() != last.Branch {
		rtn.BranchChanged = true
	}
	if ref.Hash().String() == last.Head {
		return rtn, nil
	}

	headCommit, err := f.repo.CommitObject(ref.Hash())
	if err != nil {
		return nil, xerrors.Errorf("CommitObject(HEAD) error: %w", err)
	}
	baseCommit, err := f.repo.CommitObject(plumbing.NewHash(last.Head))
	if err != nil {
		// 前の HEAD が無い（履歴の整理などで消えた）
		rtn.Rewound = true
		return rtn, nil
	}
	added, anc, err := f.commitsAfter(baseCommit, headCommit)
	if err != nil {
		return nil, xerrors.Errorf("commitsAfter() error: %w", err)
	}
	if !anc {
		rtn.Rewound = true
		return rtn, nil
	}

	system := SystemSig().Name
	for _, c := range added {
		if c.Author.Name == system {
			continue
		}
		rtn.Count++
		if len(rtn.Commits) < limit {
			body, _ := ParseWork(c.Message)
			rtn.Commits = append(rtn.Commits, &ExternalCommit{
				Hash:    c.Hash.String(),
				Message: body,
				Author:  c.Author.Name,
				When:    c.Author.When,
			})
		}
	}
	return rtn, nil
}

// commitsAfter は、base より後に増えた head までの記録を新しい順に返す。base が head の祖先でなければ anc は false。
//
// ふつうは枝分かれの無い記録が増えるだけなので、head から親を順に辿り、base に着いたらそこで止める（増えた分しか読まない）。
// 履歴の全部を辿ると、バインダーを開くのが記録の数に比例して遅くなる（_docs/frontend-performance.md）。
// 途中に取り込み（親が 2 つ）があれば、どちらの枝が増えた分かは base の履歴が無いと決められないので、全部を辿る。
func (f *FileSystem) commitsAfter(base, head *object.Commit) (added []*object.Commit, anc bool, err error) {

	for c := head; ; {
		if c.Hash == base.Hash {
			return added, true, nil
		}
		if len(c.ParentHashes) == 0 {
			return nil, false, nil
		}
		if len(c.ParentHashes) > 1 {
			return commitsAfterMerge(base, head)
		}
		added = append(added, c)
		c, err = f.repo.CommitObject(c.ParentHashes[0])
		if err != nil {
			return nil, false, xerrors.Errorf("CommitObject(parent) error: %w", err)
		}
	}
}

// commitsAfterMerge は、取り込みを含む commitsAfter。base から辿れる記録を除いて head から辿る
// （枝が合流していても数え過ぎない）。base と head の履歴を全部読む。
func commitsAfterMerge(base, head *object.Commit) ([]*object.Commit, bool, error) {

	anc, err := base.IsAncestor(head)
	if err != nil {
		return nil, false, xerrors.Errorf("IsAncestor() error: %w", err)
	}
	if !anc {
		return nil, false, nil
	}

	seen := map[plumbing.Hash]bool{}
	err = object.NewCommitPreorderIter(base, nil, nil).ForEach(func(c *object.Commit) error {
		seen[c.Hash] = true
		return nil
	})
	if err != nil {
		return nil, false, xerrors.Errorf("walk(base) error: %w", err)
	}

	var added []*object.Commit
	err = object.NewCommitPreorderIter(head, seen, nil).ForEach(func(c *object.Commit) error {
		added = append(added, c)
		return nil
	})
	if err != nil {
		return nil, false, xerrors.Errorf("walk(head) error: %w", err)
	}
	return added, true, nil
}

// UnrecordedTableFiles は、記録されていない db/*.csv と binder.json を返す。
// どちらも未記録一覧（Status）に出ないので、外部のツールが書いたまま記録しないと、
// 次に Binder がそのテーブルを記録するとき（ノートの作成など）に、ユーザの操作として黙って混ざる。
// 中身を HEAD の blob と比べる（Windows で go-git の Status が mtime で誤検知するため）。
// 作業ツリーに無いものは対象にしない（消えたテーブルは開くときに作り直される）。
func (f *FileSystem) UnrecordedTableFiles() ([]string, error) {
	tree := f.getHeadTree()
	if tree == nil {
		return nil, nil
	}
	var rtn []string
	for _, p := range append(allTableFiles(), BinderMetaFile) {
		if _, err := f.fs.Stat(p); err != nil {
			continue
		}
		mod, err := f.isActuallyModifiedWithTree(tree, p)
		if err != nil {
			return nil, xerrors.Errorf("isActuallyModifiedWithTree(%s) error: %w", p, err)
		}
		if mod {
			rtn = append(rtn, p)
		}
	}
	return rtn, nil
}

// CommitUnrecordedTables は UnrecordedTableFiles をシステム署名で記録する。記録したファイルを返す。
func (f *FileSystem) CommitUnrecordedTables() ([]string, error) {
	files, err := f.UnrecordedTableFiles()
	if err != nil {
		return nil, xerrors.Errorf("UnrecordedTableFiles() error: %w", err)
	}
	if len(files) == 0 {
		return nil, nil
	}
	for _, p := range files {
		if err := f.AddFile(p); err != nil {
			return nil, xerrors.Errorf("AddFile(%s) error: %w", p, err)
		}
	}
	if err := f.AutoCommit(M("External", "unrecorded tables"), files...); err != nil {
		return nil, xerrors.Errorf("AutoCommit() error: %w", err)
	}
	return files, nil
}
