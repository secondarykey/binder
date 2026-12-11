package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"

	"binder/log"

	"github.com/flopp/go-findfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/xerrors"
)

// フォント名の一覧は、アプリを動かしている間は覚えておく。
// 入っているフォントを全部開くので、数百のフォントがある環境では 1 回に数十〜数百 ms かかる。
// 動かしている間に入れたフォントは、起動し直すと出る
var (
	fontNamesMu    sync.Mutex
	fontNamesCache []string
)

// FontNames はシステムにインストールされたフォント名の一覧を返す。
// 2 回目からは覚えておいたものを返す（呼び出し側が書き換えてもよいように写しを返す）。
func FontNames() []string {
	fontNamesMu.Lock()
	defer fontNamesMu.Unlock()
	if fontNamesCache == nil {
		fontNamesCache = scanFontNames()
	}
	return slices.Clone(fontNamesCache)
}

// scanFontNames は入っているフォントを全部開いて、ファミリー名を重ねずに並べる
func scanFontNames() []string {

	paths := findfont.List()

	// ファイルごとに互いに関係しないので並行して開く（ほとんどがファイルの読み込みの待ち）
	found := make([][]string, len(paths))
	idx := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.NumCPU(), 8) {
		wg.Go(func() {
			for i := range idx {
				n, err := getFontNames(paths[i])
				found[i] = n
				if err != nil {
					log.Warnf("Font Name error:%s\n%+v", filepath.Base(paths[i]), err)
				}
			}
		})
	}
	for i := range paths {
		idx <- i
	}
	close(idx)
	wg.Wait()

	families := make(map[string]struct{})
	names := []string{}
	for _, n := range found {
		for _, name := range n {
			if _, ok := families[name]; !ok {
				families[name] = struct{}{}
				names = append(names, name)
			}
		}
	}

	sort.Strings(names)

	return names
}

// getFontNames はフォントファイル（.ttc ならその中の全部）のファミリー名を返す。
// ファイルを丸ごとは読まず、名前の表（name）を引くのに要るところだけを読む
// （日本語のフォントは 1 つで数十 MB あるため）。
func getFontNames(p string) ([]string, error) {

	var names []string

	f, err := os.Open(p)
	if err != nil {
		return nil, xerrors.Errorf("os.Open() error: %w", err)
	}
	defer f.Close()

	fonts, err := opentype.ParseCollectionReaderAt(f)
	if err != nil {
		return nil, xerrors.Errorf("opentype.ParseCollectionReaderAt() error: %w", err)
	}

	var buf sfnt.Buffer
	for idx := 0; idx < fonts.NumFonts(); idx++ {
		fnt, err := fonts.Font(idx)
		if err != nil {
			continue
		}

		name, err := fnt.Name(&buf, sfnt.NameIDFamily)
		if err != nil {
			continue
		}
		names = append(names, name)
	}

	return names, nil
}
