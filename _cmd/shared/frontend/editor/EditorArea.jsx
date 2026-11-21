import { useRef, useState, useCallback, useEffect, useLayoutEffect, memo } from "react";

/**
 * 行番号ガター。
 *
 * 論理行の折り返し行数ぶん visual 行を出す。先頭行に番号、折り返した継続行は
 * 空白（&nbsp;）にして textarea の各行と 1 対 1 で揃える。
 *
 * 打鍵のたびに全行ぶんの要素を作り直さないよう、memo にして props が同じなら描き直さない。
 * 折り返し行数は配列ではなく文字列（wrapsKey: "1,2,1"）で受ける（中身が同じなら同じとみなせる）。
 */
const LineNumbers = memo(function LineNumbers({ wrapsKey, style, activeLine, errorLine, onErrorLineDoubleClick, gutterRef }) {
  const wraps = wrapsKey.split(',');
  return (
    <div className="editorLineNumbers" ref={gutterRef} style={style}>
      {wraps.flatMap((w, i) => {
        const n = Number(w) || 1;
        return Array.from({ length: n }, (_, r) => (
          <div
            key={`${i}_${r}`}
            className={`editorLineNumber${r === 0 && activeLine === i + 1 ? ' active' : ''}${errorLine === i + 1 ? ' error' : ''}`}
            onDoubleClick={errorLine === i + 1 ? onErrorLineDoubleClick : undefined}
          >
            {r === 0 ? i + 1 : ' '}
          </div>
        ));
      })}
    </div>
  );
});

/**
 * 行番号ガター + textarea を一体化したエディタエリアコンポーネント
 *
 * Props:
 *   text            - 表示・編集するテキスト
 *   style           - textarea / 行番号に適用するスタイル（フォント・色など）
 *   showLineNumbers - 行番号ガターを表示するか（デフォルト: true）
 *   wordWrap        - テキスト折り返しを有効にするか（デフォルト: true）
 *   onKeyDown       - キーダウンハンドラ
 *   onChange        - テキスト変更ハンドラ
 *   onSelect        - 選択範囲の変更ハンドラ（textarea の外でドラッグを離したときも呼ばれる）
 *   onScroll        - textarea のスクロールハンドラ（行番号ガターの同期のあとに呼ぶ）
 *   dropTarget      - textarea に付与する Wails ファイルドロップ用の data 属性
 *                     （data-file-drop-target 等。未指定ならドロップ先にしない）
 *   readOnly        - 読めるが書けない textarea にする（Binder の読み取り専用で開いたとき）。
 *                     カーソル移動・選択・コピーはできる。ドロップ先にもしない
 */
function EditorArea({ text, style, showLineNumbers = true, wordWrap = true, activeLine, errorLine, onErrorLineDoubleClick, onKeyDown, onChange, onSelect, onScroll, onPaste, onCursorMove, onCompositionStart, onCompositionEnd, dropTarget, readOnly = false }) {
  const lineNumbersRef = useRef(null);
  // 折り返し行数は下のキャッシュ（行テキスト → 行数）から描画のたびに引く。
  // 行の位置（何行目か）で持つと、開くものを切り替えた直後に前の本文の行数を当ててしまい、
  // 計測し直すまで行番号がずれて見える。この state は計測し終えたら描き直すためだけのもの
  const [, setMeasured] = useState(0);
  // エディタがまだサイズ未確定（幅0）で計測できない時のリトライ回数
  const retryRef = useRef(0);
  // 行テキスト → 折り返し行数のキャッシュ。同じ幅・フォントなら同じ行テキストは
  // 同じ折り返し数になるため、テキスト変更時は未計測の行だけ実測すればよい
  // （通常の入力では編集中の 1 行のみ）。envKey は計測条件が変わった検出用
  const wrapCacheRef = useRef(new Map());
  const envKeyRef = useRef('');

  /**
   * 各論理行の折り返し行数を算出する。
   *
   * 行番号ガターは visual 行ごとに1行を描画し、論理行の先頭 visual 行に番号を、
   * 折り返した継続行は空白を表示する（例: 5行のうち3行目だけ折り返す場合、
   * 表示は6 visual 行で行番号は「1 2 3 空 4 5」）。各ガター行は textarea と同じ
   * 自然な行高で並ぶため、textarea の各行と 1 対 1 で揃う（高さの決め打ちなし）。
   *
   * 折り返し行数は textarea と同じ内容幅・フォント・折り返し条件のミラーで実測する。
   */
  const calcLineWraps = useCallback(() => {
    // wordWrap OFF は折り返さないので全行 1（計測不要）
    if (!wordWrap) {
      retryRef.current = 0;
      return;
    }

    const textarea = document.querySelector('#editor');
    const cs = textarea ? window.getComputedStyle(textarea) : null;

    const paddingLeft = cs ? (parseFloat(cs.paddingLeft) || 0) : 0;
    const paddingRight = cs ? (parseFloat(cs.paddingRight) || 0) : 0;
    const availWidth = textarea ? textarea.clientWidth - paddingLeft - paddingRight : 0;

    // エディタがまだレイアウトされていない（幅0）と計測できないので、測れるように
    // なるまで次フレームで再試行する（上限付きで無限ループを防ぐ）。
    if (!textarea || availWidth <= 0) {
      if (retryRef.current < 60) {
        retryRef.current++;
        requestAnimationFrame(() => calcRef.current());
      }
      return;
    }
    retryRef.current = 0;

    // 計測条件（幅・フォント・折り返し設定）が変わったらキャッシュを破棄
    const cache = wrapCacheRef.current;
    const envKey = [availWidth, cs.fontFamily, cs.fontSize, cs.fontWeight, cs.fontStyle,
      cs.lineHeight, cs.letterSpacing, cs.textTransform, cs.tabSize, cs.wordBreak].join('|');
    let changed = false;
    if (envKey !== envKeyRef.current) {
      envKeyRef.current = envKey;
      cache.clear();
      changed = true;
    }
    // 肥大化の保険（巨大ファイルの編集を長時間続けた場合）
    if (cache.size > 20000) {
      cache.clear();
      changed = true;
    }

    const lines = text.split('\n');
    // キャッシュに無いユニーク行だけ実測する（空行は常に 1）
    const missing = [];
    const missingSet = new Set();
    for (const line of lines) {
      if (line === '' || cache.has(line) || missingSet.has(line)) continue;
      missingSet.add(line);
      missing.push(line);
    }

    if (missing.length > 0) {
      // textarea の内容幅・折り返し条件を再現するミラー
      const mirror = document.createElement('div');
      const s = mirror.style;
      s.position = 'absolute';
      s.top = '-9999px';
      s.left = '-9999px';
      s.visibility = 'hidden';
      s.boxSizing = 'content-box';
      s.padding = '0';
      s.border = '0';
      s.width = availWidth + 'px';
      s.height = 'auto';
      ['fontFamily', 'fontSize', 'fontWeight', 'fontStyle', 'lineHeight',
        'letterSpacing', 'textTransform', 'tabSize'].forEach((p) => { s[p] = cs[p]; });
      s.whiteSpace = 'pre-wrap';
      s.overflowWrap = 'break-word'; // textarea(wrap=soft) と同様に長い単語も折り返す
      s.wordBreak = cs.wordBreak;

      // 1 visual 行の高さ基準（プローブ）と各行要素を一括追加し reflow を 1 回にする
      const probe = document.createElement('div');
      probe.textContent = 'X';
      mirror.appendChild(probe);
      const lineEls = missing.map((line) => {
        const d = document.createElement('div');
        d.textContent = line;
        mirror.appendChild(d);
        return d;
      });

      document.body.appendChild(mirror);
      const unit = probe.offsetHeight || 1;
      missing.forEach((line, i) => {
        cache.set(line, Math.max(1, Math.round(lineEls[i].offsetHeight / unit)));
      });
      document.body.removeChild(mirror);
      changed = true;
    }

    // キャッシュが変わったときだけ描き直す
    if (changed) setMeasured((n) => n + 1);
  }, [text, style, wordWrap]);

  // 計測は重いため、連続入力・連続リサイズでは rAF で 1 フレーム 1 回に間引く。
  // rAF はスケジュール時点のクロージャを実行するため、コアレッシングで最新の計算関数を
  // 取りこぼさないよう ref 経由で常に最新の calcLineWraps を呼ぶ。
  const calcRef = useRef(calcLineWraps);
  calcRef.current = calcLineWraps;

  const rafRef = useRef(0);
  const scheduleCalc = useCallback(() => {
    if (rafRef.current) return;
    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = 0;
      calcRef.current();
    });
  }, []);

  useEffect(() => {
    return () => {
      if (rafRef.current) {
        cancelAnimationFrame(rafRef.current);
        // cancel 後に必ず 0 へ戻す。戻さないと StrictMode の mount→unmount→remount や
        // 再マウント時に rafRef が予約IDのまま固着し、scheduleCalc が永久に
        // early-return して計測（calc）が一度も走らなくなる。
        rafRef.current = 0;
      }
    };
  }, []);

  // テキスト・フォント・折り返し変更時に再計算。
  // 通常の入力で変わるのは編集中の 1 行なので、次のフレームへ間引く。
  // 測っていない行が複数ある（開くものを切り替えた・貼り付けた）ときは、行番号がずれたまま
  // 1 フレーム描かれないよう、描画の前にその場で測る
  useLayoutEffect(() => {
    if (wordWrap) {
      const cache = wrapCacheRef.current;
      let unknown = 0;
      for (const line of text.split('\n')) {
        if (line === '' || cache.has(line)) continue;
        if (++unknown > 1) break;
      }
      if (unknown > 1) {
        calcRef.current();
        return;
      }
    }
    scheduleCalc();
  }, [text, style, wordWrap, scheduleCalc]);

  // textarea のリサイズ時に再計算（スプリッター操作など）
  useEffect(() => {
    const textarea = document.querySelector('#editor');
    if (!textarea) return;
    const observer = new ResizeObserver(scheduleCalc);
    observer.observe(textarea);
    return () => observer.disconnect();
  }, [scheduleCalc]);

  /**
   * テキストエリアのスクロールに合わせて行番号ガターを同期
   */
  const handleEditorScroll = (e) => {
    if (lineNumbersRef.current) {
      lineNumbersRef.current.scrollTop = e.target.scrollTop;
    }
    onScroll?.(e);
  };

  // 行番号ガターへ渡す折り返し行数（"1,2,1" の形）
  const wrapCache = wrapCacheRef.current;
  const wrapsKey = showLineNumbers
    ? text.split('\n').map((line) => (!wordWrap || line === '' ? 1 : wrapCache.get(line) ?? 1)).join(',')
    : '';

  // エラー行のダブルクリック。ガターを描き直させないよう、渡す関数は変えずに中で最新のものを呼ぶ
  const errorDblClickRef = useRef(onErrorLineDoubleClick);
  errorDblClickRef.current = onErrorLineDoubleClick;
  const handleErrorLineDoubleClick = useCallback((e) => errorDblClickRef.current?.(e), []);

  const textareaStyle = wordWrap
    ? { ...style, whiteSpace: 'pre-wrap' }
    : { ...style, whiteSpace: 'pre', overflowX: 'auto' };

  return (
    <div className="editorArea">
      {showLineNumbers && (
        <LineNumbers
          wrapsKey={wrapsKey}
          style={style}
          activeLine={activeLine}
          errorLine={errorLine}
          onErrorLineDoubleClick={handleErrorLineDoubleClick}
          gutterRef={lineNumbersRef}
        />
      )}
      <textarea
        id="editor"
        style={textareaStyle}
        wrap={wordWrap ? 'soft' : 'off'}
        value={text}
        readOnly={readOnly}
        onKeyDown={onKeyDown}
        onChange={onChange}
        onSelect={onSelect}
        onPaste={readOnly ? undefined : onPaste}
        onClick={onCursorMove}
        onKeyUp={onCursorMove}
        onCompositionStart={onCompositionStart}
        onCompositionEnd={onCompositionEnd}
        onScroll={handleEditorScroll}
        {...(readOnly ? {} : dropTarget)}
      />
    </div>
  );
}

export default EditorArea;
