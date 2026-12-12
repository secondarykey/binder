package json

// Unreferenced はどこからも参照されていない（浮いている）図・アセット・レイヤー。
// バインダー設定の「使われていないデータ」で一覧にし、開く・消すために返す。
type Unreferenced struct {
	Id       string `json:"id"`
	Type     string `json:"type"` // "diagram" / "asset" / "layer"（structures の type）
	Name     string `json:"name"`
	Alias    string `json:"alias"`
	ParentId string `json:"parentId"`
	// ParentName は置き場所（図・アセットはノート、レイヤーはアセット）の名前
	ParentName string `json:"parentName"`
	Private    bool   `json:"private"`
	// HasLayers はアセットがレイヤーを持っているか（アセットのみ）。
	// レイヤーを持つアセットは、レイヤーを先に消さないと消せない
	HasLayers bool `json:"hasLayers"`
}
