package json

// DoctorReport はバインダーを開いたときに知らせること（画面向け）。
// 整合性を修復した内容（binder.DoctorReport）と、外部の変更（binder.ExternalReport）。
// スナックバーは 1 つずつしか出せないので、1 つにまとめて渡す。
type DoctorReport struct {
	Items []*DoctorItem `json:"items"`
	// External は外部の変更。無ければ null
	External *ExternalReport `json:"external"`
}

// ExternalReport は開いたときに見つけた外部の変更（_docs/ai-editing.md の穴 3）。
type ExternalReport struct {
	// Count は前に Binder が閉じたあとに増えた記録の数（Binder 自身の自動の記録は数えない）
	Count int `json:"count"`
	// Commits は増えた記録（新しい順。多ければ先頭の一部）
	Commits []*HistoryEntryBy `json:"commits"`
	// Rewound はブランチの切り替えか巻き戻しがあった（このとき Count は 0）
	Rewound bool `json:"rewound"`
	// Unrecorded は記録されていなかったので開いたときに記録したファイル（db/*.csv・binder.json）
	Unrecorded []string `json:"unrecorded"`
	// Crashed は前回 Binder が正しく閉じなかった（Commits に Binder での記録も含む）
	Crashed bool `json:"crashed"`
}

// HistoryEntryBy は記録した人付きの記録 1 件。
type HistoryEntryBy struct {
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Author  string `json:"author"`
	When    string `json:"when"` // RFC3339
}

// DoctorItem は修復した 1 件。
//
// Kind:
//   - "orphan"     — 一覧（structures）に無かった実体を index 直下に戻した
//   - "recreated"  — 実体ファイルが無かったので空で作り直した（本文は失われている）
//   - "row"        — 実体テーブルの行が無かったので最小の情報で補った
//   - "reparented" — 親が無かったので index 直下へ移した
type DoctorItem struct {
	Id   string `json:"id"`
	Typ  string `json:"typ"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}
