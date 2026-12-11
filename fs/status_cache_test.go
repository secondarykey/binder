package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"binder/entity"
)

// newStatusTestFS は Status キャッシュ検証用の一時リポジトリを作成し、
// ノートを1件コミット済みの状態にして返す。
func newStatusTestFS(t *testing.T) (*FileSystem, string, *entity.Note) {
	t.Helper()
	dir := t.TempDir()
	f, err := New(dir)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	n := &entity.Note{}
	n.Id = "status-cache-note"
	n.Alias = "status-cache-alias"
	if _, err := f.CreateNoteFile(n); err != nil {
		t.Fatalf("CreateNoteFile() error: %v", err)
	}
	if err := f.WriteNoteText(n.Id, []byte("# v1\n")); err != nil {
		t.Fatalf("WriteNoteText() error: %v", err)
	}
	if err := f.Commit(M("Create Note", n.Id), NoteFile(n.Id)); err != nil {
		t.Fatalf("Commit() error: %v", err)
	}
	return f, dir, n
}

// TestStatusCacheAndInvalidate は Status() が TTL 内はキャッシュを返し、
// invalidateStatus() で即時に再計算されることを検証する。
func TestStatusCacheAndInvalidate(t *testing.T) {
	f, dir, n := newStatusTestFS(t)

	// コミット直後: 変更なしの結果がキャッシュされる
	s, err := f.Status()
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(s) != 0 {
		t.Fatalf("want clean status, got %d entries", len(s))
	}
	if f.statusAt.IsZero() {
		t.Error("Status() の結果がキャッシュされていない")
	}

	// fs を経由しない外部変更は TTL 内はキャッシュに隠れる（= キャッシュが返っている）
	p := filepath.Join(dir, filepath.FromSlash(NoteFile(n.Id)))
	if err := os.WriteFile(p, []byte("# external change\n"), 0644); err != nil {
		t.Fatalf("os.WriteFile() error: %v", err)
	}
	s, err = f.Status()
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(s) != 0 {
		t.Errorf("TTL 内はキャッシュが返るはずが、外部変更が見えている: %d entries", len(s))
	}

	// 無効化後は外部変更が反映される
	f.invalidateStatus()
	s, err = f.Status()
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(s) != 1 {
		t.Errorf("invalidate 後は外部変更が見えるはず: got %d entries", len(s))
	}
}

// TestStatusReflectsFsWriteImmediately は fs 経由の書き込みが
// キャッシュに関係なく即時に Status() に反映されることを検証する。
func TestStatusReflectsFsWriteImmediately(t *testing.T) {
	f, _, n := newStatusTestFS(t)

	// キャッシュを作る
	if _, err := f.Status(); err != nil {
		t.Fatalf("Status() error: %v", err)
	}

	// fs 経由の書き込みは writeFile 内で invalidate される
	if err := f.WriteNoteText(n.Id, []byte("# v2\n")); err != nil {
		t.Fatalf("WriteNoteText() error: %v", err)
	}
	s, err := f.Status()
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(s) != 1 {
		t.Errorf("fs 経由の変更が即時反映されていない: got %d entries", len(s))
	}

	// コミットで再び変更なしに戻る（commit 内で invalidate される）
	if err := f.Commit(M("Update Note", n.Id), NoteFile(n.Id)); err != nil {
		t.Fatalf("Commit() error: %v", err)
	}
	s, err = f.Status()
	if err != nil {
		t.Fatalf("Status() error: %v", err)
	}
	if len(s) != 0 {
		t.Errorf("コミット後は変更なしのはず: got %d entries", len(s))
	}
}

// TestNoteStatusCacheAndInvalidate は 1 件ずつの状態確認（SetNoteStatus）が
// 素の git status のキャッシュを使い、fs 経由の書き込み・コミットは即時に反映されることを検証する。
func TestNoteStatusCacheAndInvalidate(t *testing.T) {
	f, dir, n := newStatusTestFS(t)

	updated := func() entity.Status {
		t.Helper()
		if err := f.SetNoteStatus(n); err != nil {
			t.Fatalf("SetNoteStatus() error: %v", err)
		}
		return n.UpdatedStatus
	}

	// コミット直後: 変更なし。結果がキャッシュされる
	if got := updated(); got != entity.NothingStatus {
		t.Fatalf("コミット直後: got %d, want NothingStatus", got)
	}
	if f.rawStatus == nil {
		t.Error("git status の結果がキャッシュされていない")
	}

	// fs を経由しない外部変更は TTL 内はキャッシュに隠れる（= キャッシュが返っている）
	p := filepath.Join(dir, filepath.FromSlash(NoteFile(n.Id)))
	if err := os.WriteFile(p, []byte("# external change\n"), 0644); err != nil {
		t.Fatalf("os.WriteFile() error: %v", err)
	}
	if got := updated(); got != entity.NothingStatus {
		t.Errorf("TTL 内はキャッシュが返るはずが、外部変更が見えている: got %d", got)
	}

	// fs 経由の書き込みは即時に反映される
	if err := f.WriteNoteText(n.Id, []byte("# v2\n")); err != nil {
		t.Fatalf("WriteNoteText() error: %v", err)
	}
	if got := updated(); got != entity.UpdatedStatus {
		t.Errorf("fs 経由の変更が即時反映されていない: got %d", got)
	}

	// コミットで変更なしに戻る
	if err := f.Commit(M("Update Note", n.Id), NoteFile(n.Id)); err != nil {
		t.Fatalf("Commit() error: %v", err)
	}
	if got := updated(); got != entity.NothingStatus {
		t.Errorf("コミット後は変更なしのはず: got %d", got)
	}
}

// blockScans は走査を数え、release を閉じるまで走査の中で止める。戻り値は走査の回数と release を閉じる関数
func blockScans(t *testing.T) (*atomic.Int32, func()) {
	t.Helper()
	var count atomic.Int32
	release := make(chan struct{})
	scanWorktreeHook = func() {
		count.Add(1)
		<-release
	}
	var once sync.Once
	open := func() { once.Do(func() { close(release) }) }
	t.Cleanup(func() {
		open()
		scanWorktreeHook = nil
	})
	return &count, open
}

// waitScans は走査の回数が n になるまで待つ
func waitScans(t *testing.T, count *atomic.Int32, n int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for count.Load() < n {
		if time.Now().After(deadline) {
			t.Fatalf("走査が %d 回始まらない（%d 回）", n, count.Load())
		}
		time.Sleep(time.Millisecond)
	}
}

// TestWorktreeStatusSharesInflightScan は、走査中に重なった Status() と 1 件ずつの状態確認が
// 新たに走査せず、走査中のものの結果を使うことを確かめる（開いた直後のツリーとエディタ）。
func TestWorktreeStatusSharesInflightScan(t *testing.T) {
	f, _, n := newStatusTestFS(t)
	if err := f.WriteNoteText(n.Id, []byte("# v2\n")); err != nil {
		t.Fatalf("WriteNoteText() error: %v", err)
	}
	count, release := blockScans(t)

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := f.worktreeStatus()
		errs <- err
	}()
	waitScans(t, count, 1)

	for i := 0; i < 3; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s, err := f.Status()
			if err == nil && len(s) != 1 {
				err = fmt.Errorf("Status(): got %d entries, want 1", len(s))
			}
			errs <- err
		}()
		go func() {
			defer wg.Done()
			note := *n
			err := f.SetNoteStatus(&note)
			if err == nil && note.UpdatedStatus != entity.UpdatedStatus {
				err = fmt.Errorf("SetNoteStatus(): got %d, want UpdatedStatus", note.UpdatedStatus)
			}
			errs <- err
		}()
	}
	// 後から来た呼び出しが待ちに入るまでの猶予。間に合わなくてもキャッシュを使うので、走査は 1 回のまま
	time.Sleep(50 * time.Millisecond)
	release()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if got := count.Load(); got != 1 {
		t.Errorf("走査の回数: got %d, want 1", got)
	}
}

// TestWorktreeStatusDoesNotShareAfterInvalidate は、走査中に無効化されたら、
// その後の呼び出しは走査中のものに相乗りせず調べ直し、古い走査の結果を覚えないことを確かめる。
func TestWorktreeStatusDoesNotShareAfterInvalidate(t *testing.T) {
	f, _, _ := newStatusTestFS(t)
	count, release := blockScans(t)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		f.worktreeStatus()
	}()
	waitScans(t, count, 1)

	f.statusMu.Lock()
	want := f.statusGen + 1
	f.statusMu.Unlock()
	f.invalidateStatus()
	go func() {
		defer wg.Done()
		f.worktreeStatus()
	}()
	waitScans(t, count, 2)
	release()
	wg.Wait()

	f.statusMu.Lock()
	gen, cached, inflight := f.statusGen, f.rawStatus != nil, f.rawCall
	f.statusMu.Unlock()
	if !cached {
		t.Error("無効化の後に始まった走査の結果が覚えられていない")
	}
	if inflight != nil {
		t.Error("走査が終わっても rawCall が残っている")
	}
	if gen != want {
		t.Errorf("statusGen: got %d, want %d（走査の後で無効化されていない前提が崩れている）", gen, want)
	}
}
