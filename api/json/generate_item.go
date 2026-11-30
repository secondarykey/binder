package json

// GenerateItem は GenerateAll API に渡す公開対象アイテムを表す。
type GenerateItem struct {
	Mode string `json:"mode"` // "note", "diagram", "assets"
	Id   string `json:"id"`
	Data string `json:"data"` // note: レンダリング済みHTML, diagram: SVG文字列, asset: ""
}

// 公開（GenerateAll）の段。画面の進み具合の表示に使う。
// 画面がアイテムを描く段（"render"）はフロントだけで数えるので、ここには無い。
const (
	PublishPhaseWrite  = "write"  // HTML を作って docs へ書き出す（Current / Total で数える）
	PublishPhaseRecord = "record" // まとめて記録する（数えられない）
)

// PublishProgress は GenerateAll の進み具合。1 件書き出すたびと、記録を始めるときに知らせる。
type PublishProgress struct {
	Phase   string `json:"phase"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
}
