package api

import (
	"binder/api/json"
	"testing"
)

type recordingPublishEmitter struct {
	got []json.PublishProgress
}

func (e *recordingPublishEmitter) EmitPublishProgress(p *json.PublishProgress) {
	e.got = append(e.got, *p)
}

// GenerateAll は、書き出しを 1 件済むごとに知らせ、最後に記録の段を知らせる。
// 画面は書き出しを 50〜100%、記録を進みの読めない表示にする（src/publish-progress.js）。
func TestGenerateAllEmitsProgress(t *testing.T) {
	f := newClosedFixture(t, "api_publish_progress")
	em := &recordingPublishEmitter{}
	f.app.PublishEmitter = em

	ids := f.noteIds()
	var items []*json.GenerateItem
	for _, id := range ids {
		items = append(items, &json.GenerateItem{Mode: "note", Id: id, Data: "<p>progress</p>"})
	}
	if _, err := f.app.GenerateAll(items, "progress"); err != nil {
		t.Fatalf("GenerateAll() error: %v", err)
	}

	n := len(items)
	if len(em.got) != n+2 {
		t.Fatalf("知らせの数 = %d, want %d: %+v", len(em.got), n+2, em.got)
	}
	for i := 0; i <= n; i++ {
		want := json.PublishProgress{Phase: json.PublishPhaseWrite, Current: i, Total: n}
		if em.got[i] != want {
			t.Errorf("got[%d] = %+v, want %+v", i, em.got[i], want)
		}
	}
	last := json.PublishProgress{Phase: json.PublishPhaseRecord, Current: n, Total: n}
	if em.got[n+1] != last {
		t.Errorf("最後 = %+v, want %+v", em.got[n+1], last)
	}
}

// PublishEmitter が無くても GenerateAll は動く。
func TestGenerateAllWithoutEmitter(t *testing.T) {
	f := newClosedFixture(t, "api_publish_progress_nil")
	items := []*json.GenerateItem{{Mode: "note", Id: f.noteId, Data: "<p>x</p>"}}
	if _, err := f.app.GenerateAll(items, "no emitter"); err != nil {
		t.Fatalf("GenerateAll() error: %v", err)
	}
}
