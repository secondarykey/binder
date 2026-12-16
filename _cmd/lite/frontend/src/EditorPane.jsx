import { useState, useCallback, useRef, useEffect, useLayoutEffect } from 'react';
import { Box, IconButton, Tooltip } from '@mui/material';
import WrapTextIcon from '@mui/icons-material/WrapText';
import FormatListNumberedIcon from '@mui/icons-material/FormatListNumbered';
import EditorArea from '@shared/editor/EditorArea';
import SearchBar from '@shared/editor/SearchBar';
import Autocomplete from '@shared/editor/Autocomplete';
import { handleMarkdownKeyDown } from '@shared/editor/markdown-keys';
import { useAutocomplete } from '@shared/editor/useAutocomplete';
import { useUndoHistory } from '@shared/editor/useUndoHistory';
import { clipboardImage, fileToBase64, markdownImage } from '@shared/editor/image-paste';
import { captureViewState, restoreViewState } from '@shared/editor/view-state';
import { useViewZoom } from '@shared/editor/useViewZoom';
import { zoomFontSize } from '@shared/editor/view-zoom';
import ZoomIndicator from '@shared/editor/ZoomIndicator';
import { useScrollbarOffset, useHScrollbarOffset } from './useHasScrollbar';
import { Events } from '@wailsio/runtime';

import './language';
import { useTranslation } from 'react-i18next';

/**
 * エディタペイン
 * EditorArea + SearchBar をラップし、Ctrl+F 検索を提供する
 *
 * onSaveImage を渡すと、画像の貼り付けを受け付ける。
 * onSaveImage({ data, ext }) は画像を保存し、本文に書く相対パスを返す。
 * onError(titleKey, err) は貼り付けた画像を保存できなかったときに呼ぶ。
 *
 * viewKey は今のタブの ID。textarea は全タブで使い回すため、カーソル・選択範囲・スクロールを
 * viewKey ごとに覚えておき、viewKey が変わったら（タブを切り替えたら）そのタブの位置へ戻す。
 * 元に戻す（Ctrl+Z）の記録も viewKey ごとに持つので、タブを切り替えて戻ってきても戻せる。
 *
 * Ctrl+ホイールで表示倍率を変えられる（フォントサイズに掛けるだけで、設定は変えない）。
 * 倍率はタブを切り替えてもそのまま。
 */
function EditorPane({ viewKey, text, onChange, wordWrap, onWordWrapToggle, showLineNumbers, onLineNumbersToggle, font, tabSize = 4, autocompleteTriggers = [], onCursorLineChange, onSaveImage, onError }) {
  const { t } = useTranslation();
  const view = useViewZoom();
  const wrapBtnRight = useScrollbarOffset('#editor', 6, text);
  const wrapBtnBottom = useHScrollbarOffset('#editor', 6, text);
  const [showSearch, setShowSearch] = useState(false);
  const [searchInitialQuery, setSearchInitialQuery] = useState('');
  const [replaceMode, setReplaceMode] = useState(false);
  const composingRef = useRef(false);
  const hiddenFocusRef = useRef(null);

  const handleAutocompleteSelect = useCallback((trigger, selected, replaceStart, replaceEnd) => {
    const textarea = document.querySelector('#editor');
    if (!textarea) return;
    textarea.focus();
    const filterText = textarea.value.substring(replaceStart + trigger.length, replaceEnd);
    const leadingSpaces = filterText.match(/^(\s*)/)[1];
    textarea.setSelectionRange(replaceStart, replaceEnd);
    document.execCommand('insertText', false, trigger + leadingSpaces + selected);
    requestAnimationFrame(() => {
      onChange(textarea.value);
    });
  }, [onChange]);

  const ac = useAutocomplete({
    triggers: autocompleteTriggers,
    textareaSelector: '#editor',
    composingRef,
    onSelect: handleAutocompleteSelect,
  });

  // ウィンドウフォーカス時の IME リセット
  // 同一要素の blur/focus では TSF コンテキストがリセットされないため、
  // 一度 hidden input に移してから textarea に戻す
  useEffect(() => {
    const cancel = Events.On('lite:window:focus', () => {
      if (composingRef.current) return;
      const textarea = document.querySelector('#editor');
      if (!textarea || !hiddenFocusRef.current) return;
      const active = document.activeElement;
      if (active && active !== textarea && active !== document.body && active !== hiddenFocusRef.current) return;
      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const relay = hiddenFocusRef.current;
      relay.focus();
      requestAnimationFrame(() => {
        // 中継は readOnly にしていないので、中継にいる間に打った文字が入ることがある。捨てる
        relay.value = '';
        // 戻す前にクリック等で別の欄へ移っていれば奪い返さない
        if (document.activeElement !== relay) return;
        textarea.focus();
        textarea.setSelectionRange(start, end);
      });
    });
    return () => cancel();
  }, []);

  // Ctrl+F / Ctrl+H でSearchBarを開閉（document レベルで処理）
  useEffect(() => {
    const handler = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 'f') {
        e.preventDefault();
        const textarea = document.querySelector('#editor');
        if (textarea) {
          const selected = textarea.value.substring(textarea.selectionStart, textarea.selectionEnd);
          if (selected) setSearchInitialQuery(selected);
        }
        setShowSearch(prev => {
          if (!prev) { setReplaceMode(false); return true; }
          if (replaceMode) { setReplaceMode(false); return true; }
          return false;
        });
      }
      if ((e.ctrlKey || e.metaKey) && e.key === 'h') {
        e.preventDefault();
        const textarea = document.querySelector('#editor');
        if (textarea) {
          const selected = textarea.value.substring(textarea.selectionStart, textarea.selectionEnd);
          if (selected) setSearchInitialQuery(selected);
        }
        setShowSearch(prev => {
          if (!prev) { setReplaceMode(true); return true; }
          if (!replaceMode) { setReplaceMode(true); return true; }
          return false;
        });
      }
    };
    document.addEventListener('keydown', handler);
    return () => document.removeEventListener('keydown', handler);
  }, [replaceMode]);

  const handleKeyDown = useCallback((e) => {
    if ((e.ctrlKey || e.metaKey) && (e.key === 'f' || e.key === 'h')) return;

    if (ac.handleKeyDown(e)) return;

    // Markdown入力支援（リスト継続・引用継続・Tab/Shift+Tab等）
    handleMarkdownKeyDown(e, composingRef, onChange, tabSize);
  }, [onChange, tabSize, ac]);

  // カーソル行を親へ通知する（プレビューのスクロール位置追従に使う）
  const reportCursorLine = useCallback((textarea) => {
    if (!onCursorLineChange || !textarea) return;
    const line = textarea.value.substring(0, textarea.selectionStart).split('\n').length;
    onCursorLineChange(line);
  }, [onCursorLineChange]);

  // --- タブごとのカーソル・スクロール位置 ---
  // 操作のたびに今のタブの分を書き留める。切り替えの瞬間に読むと、textarea の中身が
  // 次のタブに入れ替わったあとになるため
  const viewStatesRef = useRef(new Map());
  const viewKeyRef = useRef(viewKey);
  const recordViewState = useCallback((textarea) => {
    if (textarea) viewStatesRef.current.set(viewKeyRef.current, captureViewState(textarea));
  }, []);

  // タブを切り替えたら、そのタブで最後に見ていた位置へ戻す（初めてなら先頭）。
  // 描画の前に戻して、先頭が一瞬見えないようにする
  useLayoutEffect(() => {
    viewKeyRef.current = viewKey;
    const textarea = document.querySelector('#editor');
    if (!textarea) return;
    textarea.focus({ preventScroll: true });
    restoreViewState(textarea, viewStatesRef.current.get(viewKey));
    reportCursorLine(textarea);
  }, [viewKey]); // eslint-disable-line react-hooks/exhaustive-deps

  const handleSelect = useCallback((e) => {
    recordViewState(e.target);
  }, [recordViewState]);

  const handleScroll = useCallback((e) => {
    recordViewState(e.target);
  }, [recordViewState]);

  // クリック・キー操作でのカーソル移動
  const handleCursorMove = useCallback((e) => {
    reportCursorLine(e.target);
    recordViewState(e.target);
    ac.handleCursorMove();
  }, [reportCursorLine, recordViewState, ac.handleCursorMove]);

  const handleChange = useCallback((e) => {
    onChange(e.target.value);
    // 貼り付け・IME確定など keyup を伴わない入力でも追従させる
    reportCursorLine(e.target);
    recordViewState(e.target);
    ac.handleInput();
  }, [onChange, ac, reportCursorLine, recordViewState]);

  // 元に戻す・やり直す（Ctrl+Z / Ctrl+Y）。記録はタブごと。戻した本文は打鍵と同じ扱いで反映する
  useUndoHistory({
    docKey: viewKey ?? null,
    text,
    onApply: () => {
      const textarea = document.querySelector('#editor');
      if (textarea) handleChange({ target: textarea });
    },
  });

  // 画像を貼り付けたら保存し、カーソル位置に ![](相対パス) を入れる
  const handlePaste = useCallback((e) => {
    if (!onSaveImage) return;
    const image = clipboardImage(e.clipboardData);
    if (!image) return;
    e.preventDefault();
    const textarea = e.target;
    const start = textarea.selectionStart;
    const end = textarea.selectionEnd;
    fileToBase64(image.file)
      .then((data) => onSaveImage({ data, ext: image.ext }))
      .then((rel) => {
        if (!rel) return;
        textarea.focus();
        textarea.setSelectionRange(start, end);
        document.execCommand('insertText', false, markdownImage(rel));
      })
      .catch((err) => onError?.('lite.error.pasteImage', err));
  }, [onSaveImage, onError]);

  const handleCompositionStart = useCallback(() => {
    composingRef.current = true;
  }, []);

  const handleCompositionEnd = useCallback(() => {
    composingRef.current = true;
    requestAnimationFrame(() => {
      composingRef.current = false;
    });
  }, []);

  const handleSearchNavigate = useCallback((start, end) => {
    const textarea = document.querySelector('#editor');
    if (textarea) {
      textarea.focus();
      textarea.setSelectionRange(start, end);
    }
  }, []);

  const handleSearchClose = useCallback(() => {
    setShowSearch(false);
    setReplaceMode(false);
    document.querySelector('#editor')?.focus();
  }, []);

  const handleReplace = useCallback((absoluteStart, absoluteEnd, replacement) => {
    const textarea = document.querySelector('#editor');
    if (!textarea) return;
    textarea.focus();
    textarea.setSelectionRange(absoluteStart, absoluteEnd);
    document.execCommand('insertText', false, replacement);
    requestAnimationFrame(() => {
      onChange(textarea.value);
    });
  }, [onChange]);

  const handleReplaceAll = useCallback((matches, replacement) => {
    const textarea = document.querySelector('#editor');
    if (!textarea) return;
    textarea.focus();
    let newText = text;
    for (let i = matches.length - 1; i >= 0; i--) {
      const m = matches[i];
      newText = newText.substring(0, m.absoluteStart) + replacement + newText.substring(m.absoluteEnd);
    }
    textarea.select();
    document.execCommand('insertText', false, newText);
    requestAnimationFrame(() => {
      onChange(textarea.value);
    });
  }, [text, onChange]);

  const editorStyle = {
    fontFamily: font?.name || 'monospace',
    fontSize: zoomFontSize(font?.size || 14, view.zoom),
    color: font?.color || 'var(--text-primary)',
    backgroundColor: font?.backgroundColor || 'var(--bg-editor)',
  };

  return (
    <Box id="editorContent" ref={view.ref} sx={{ height: '100%', display: 'flex', flexDirection: 'column', position: 'relative' }}>
      {/* IME リセット用 hidden input。
        * readOnly にしない: Wails v3.0.0 ではウィンドウに戻るたびに Wails も WebView へフォーカスを戻し、
        * そこに readOnly の欄への中継が重なると、元の欄に戻しても IME が無効のまま残る */}
      <input
        ref={hiddenFocusRef}
        type="text"
        tabIndex={-1}
        aria-hidden="true"
        autoComplete="off"
        style={{ position: 'fixed', top: '-9999px', left: '-9999px', width: 0, height: 0, opacity: 0, pointerEvents: 'none' }}
      />
      <Autocomplete
        isOpen={ac.isOpen}
        items={ac.items}
        selectedIndex={ac.selectedIndex}
        position={ac.position}
        onItemClick={(idx) => ac.selectItem(idx)}
      />
      {showSearch && (
        <SearchBar
          text={text}
          onClose={handleSearchClose}
          onNavigate={handleSearchNavigate}
          initialQuery={searchInitialQuery}
          replaceMode={replaceMode}
          onReplace={handleReplace}
          onReplaceAll={handleReplaceAll}
        />
      )}
      <Box sx={{ flex: 1, overflow: 'hidden' }}>
        <EditorArea
          text={text}
          style={editorStyle}
          showLineNumbers={showLineNumbers}
          wordWrap={wordWrap}
          onKeyDown={handleKeyDown}
          onChange={handleChange}
          onSelect={handleSelect}
          onScroll={handleScroll}
          onPaste={handlePaste}
          onCursorMove={handleCursorMove}
          onCompositionStart={handleCompositionStart}
          onCompositionEnd={handleCompositionEnd}
        />
      </Box>

      {/* 行番号トグル（左上） */}
      <Tooltip title={t(showLineNumbers ? 'lite.lineNumbersOn' : 'lite.lineNumbersOff')} placement="right">
        <IconButton
          size="small"
          onClick={onLineNumbersToggle}
          sx={{
            position: 'absolute',
            top: 6,
            left: 6,
            zIndex: 10,
            color: showLineNumbers ? 'var(--text-primary)' : 'var(--text-muted)',
            backgroundColor: 'var(--bg-elevated)',
            border: '1px solid var(--border-primary)',
            borderRadius: '4px',
            width: 28,
            height: 28,
            opacity: 0.4,
            '&:hover': { opacity: 1, backgroundColor: 'var(--bg-overlay)' },
          }}
        >
          <FormatListNumberedIcon sx={{ fontSize: '16px' }} />
        </IconButton>
      </Tooltip>

      <ZoomIndicator view={view} labels={{ zoomIn: t('viewZoom.zoomIn'), zoomOut: t('viewZoom.zoomOut'), reset: t('viewZoom.reset') }} />

      {/* 折り返しトグル（右下） */}
      <Tooltip title={t(wordWrap ? 'lite.wordWrapOn' : 'lite.wordWrapOff')} placement="top">
        <IconButton
          size="small"
          onClick={onWordWrapToggle}
          sx={{
            position: 'absolute',
            bottom: wrapBtnBottom,
            right: wrapBtnRight,
            zIndex: 10,
            color: wordWrap ? 'var(--text-primary)' : 'var(--text-muted)',
            backgroundColor: 'var(--bg-elevated)',
            border: '1px solid var(--border-primary)',
            borderRadius: '4px',
            width: 28,
            height: 28,
            opacity: 0.4,
            '&:hover': { opacity: 1, backgroundColor: 'var(--bg-overlay)' },
          }}
        >
          <WrapTextIcon sx={{ fontSize: '16px' }} />
        </IconButton>
      </Tooltip>
    </Box>
  );
}

export default EditorPane;
