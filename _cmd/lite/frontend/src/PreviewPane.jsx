import { useState, useEffect, useRef, useMemo, useCallback } from 'react';
import { Box, IconButton, Tooltip } from '@mui/material';
import DescriptionIcon from '@mui/icons-material/Description';
import AccountTreeIcon from '@mui/icons-material/AccountTree';
import { useTranslation } from 'react-i18next';
import { Browser } from '@wailsio/runtime';
import HTMLFrame from '@shared/editor/HTMLFrame';
import PreviewContextMenu from '@shared/editor/PreviewContextMenu';
import ZoomIndicator from '@shared/editor/ZoomIndicator';
import { useViewZoom } from '@shared/editor/useViewZoom';
import Marked from '@shared/editor/engines/Marked';
import Mermaid from '@shared/editor/engines/Mermaid';
import { GetPreviewHTML, ReadImage } from '../bindings/binder/api/lite/app';
import { CopyToClipboard } from '../bindings/main/window';
import { useIframeScrollbarOffset } from './useHasScrollbar';

/** HTML 属性値に埋め込むためのエスケープ */
function escapeAttr(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

// プレビューで読んだ画像（data URI）を覚えておく数の上限
const IMAGE_CACHE_MAX = 100;

/**
 * プレビューペイン
 * mermaidMode に応じて Markdown または Mermaid でプレビューする。
 * 切り替えは親（App）がタブごとに管理する。
 * path（ファイル）か work（保存前のワーク）を基準に、相対パスの画像を読み込んで表示する。
 * Ctrl+ホイールで表示倍率を変えられる（図の上では図の拡大が先）。
 */
function PreviewPane({ text, mermaidMode, onToggleMode, cursorLine, path, work, onError }) {
  const { t, i18n } = useTranslation();
  const [html, setHtml] = useState('');
  const [currentTheme, setCurrentTheme] = useState(document.documentElement.dataset.theme || 'dark');
  const timerRef = useRef(null);
  const view = useViewZoom();

  // コードブロックのコピーボタン用ラベル。
  // 参照が変わると HTMLFrame がラベルを差し替えるため、言語が変わった時だけ作り直す
  const copyLabels = useMemo(() => ({
    copy: t('lite.copyCode'),
    copied: t('lite.copiedCode'),
  }), [t, i18n.language]);

  // 図の拡大・移動操作の説明（title 属性）。ホイールの扱いがモードで違う
  const panZoomHint = t('lite.panZoomHint');
  const inlinePanZoomHint = t('lite.inlinePanZoomHint');

  // 図の操作ボタンのラベル（渡すとボタンが表示される）
  const panZoomLabels = useMemo(() => ({
    zoomIn: t('lite.zoomIn'),
    zoomOut: t('lite.zoomOut'),
    reset: t('lite.resetView'),
  }), [t, i18n.language]);

  // 相対パスの画像を Go で読み、data URI で返す。入力のたびに読み直さないよう、読めたものは覚えておく
  const imageCacheRef = useRef(new Map());
  const resolveImage = useCallback(async (src) => {
    if (!path && !work) return null;
    const key = `${path || ''}|${work || ''}|${src}`;
    const cache = imageCacheRef.current;
    if (cache.has(key)) return cache.get(key);
    try {
      const uri = await ReadImage(path || '', work || '', src);
      if (cache.size >= IMAGE_CACHE_MAX) cache.clear();
      cache.set(key, uri);
      return uri;
    } catch {
      return null;
    }
  }, [path, work]);

  // iframe のスクロールバー検出（切り替えボタンの位置調整用）
  const toggleBtnRight = useIframeScrollbarOffset('iframe.htmlViewer', 6, html);

  // data-theme 属性の変更を監視してプレビューを再描画
  useEffect(() => {
    const observer = new MutationObserver(() => {
      const theme = document.documentElement.dataset.theme || 'dark';
      setCurrentTheme(theme);
    });
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(async () => {
      try {
        let bodyHTML;
        if (mermaidMode) {
          const data = await Mermaid.parse(text || '');
          // data-copy-text を持たせると HTMLFrame がコピーボタンを付ける
          bodyHTML = `<div class="binderSVG" data-copy-text="${escapeAttr(text || '')}">${data.svg}</div>`;
        } else {
          bodyHTML = await Marked.parseWithSourceLines(text || '');
        }
        const wrapped = await GetPreviewHTML(currentTheme, bodyHTML);
        setHtml(wrapped);
      } catch (err) {
        console.error('Parse error:', err);
        if (mermaidMode) {
          const errMsg = String(err.message || err).replace(/</g, '&lt;');
          try {
            const wrapped = await GetPreviewHTML(currentTheme, `<pre style="color:#e57373;white-space:pre-wrap">${errMsg}</pre>`);
            setHtml(wrapped);
          } catch {
            // フォールバック: テンプレート読み込みも失敗した場合
          }
        }
      }
    }, 300);

    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, [text, mermaidMode, currentTheme]);

  // プレビューのコンテキストメニュー（WebView既定のメニューは HTMLFrame 側で止めている）
  const [menu, setMenu] = useState({ open: false, x: 0, y: 0, kind: null, href: '', selection: '' });
  const handleContextMenu = (info) => setMenu({ ...info, open: true });
  const closeMenu = () => setMenu((m) => ({ ...m, open: false }));

  // プレビュー内の外部リンクは OS のブラウザで開く。
  // Lite にはバインダーが無いため、内部リンク（相対パス）は何も起こさない
  const handleLinkExternal = (url) => {
    Browser.OpenURL(url).catch((err) => onError?.('lite.error.openLink', err));
  };

  // コピーできなかったらエラーを出す。コードブロックのボタンは投げ直して「Copied」にしない
  const handleCopy = (text) => CopyToClipboard(text).catch((err) => onError?.('lite.error.copy', err));
  const handleCopyCode = (text) => CopyToClipboard(text).catch((err) => {
    onError?.('lite.error.copy', err);
    throw err;
  });

  return (
    <Box ref={view.ref} sx={{ height: '100%', overflow: 'hidden', position: 'relative' }}>
      <HTMLFrame
        html={html}
        onLinkExternal={handleLinkExternal}
        onContextMenu={handleContextMenu}
        unresolvedLabel={t('lite.imageNotFound')}
        resolveImage={resolveImage}
        onCopyCode={handleCopyCode}
        copyLabels={copyLabels}
        inlineMermaid={!mermaidMode}
        cursorLine={mermaidMode ? null : cursorLine}
        panZoomHint={panZoomHint}
        inlinePanZoomHint={inlinePanZoomHint}
        panZoomLabels={panZoomLabels}
        customScrollbar
        zoom={view.zoom}
        onZoomWheel={view.wheel}
        onZoomReset={view.reset}
      />

      <ZoomIndicator view={view} labels={{ zoomIn: t('viewZoom.zoomIn'), zoomOut: t('viewZoom.zoomOut'), reset: t('viewZoom.reset') }} />

      <PreviewContextMenu
        state={menu}
        onClose={closeMenu}
        onCopy={handleCopy}
        onCopyLink={handleCopy}
        onOpenExternal={handleLinkExternal}
      />

      {/* 切り替えボタン（右上に重ねて配置） */}
      <Tooltip title={mermaidMode ? 'Markdown' : 'Mermaid'} placement="left">
        <IconButton
          size="small"
          onClick={onToggleMode}
          sx={{
            position: 'absolute',
            top: 6,
            right: toggleBtnRight,
            zIndex: 10,
            color: 'var(--text-muted)',
            backgroundColor: 'var(--bg-elevated)',
            border: '1px solid var(--border-primary)',
            borderRadius: '4px',
            width: 28,
            height: 28,
            opacity: 0.4,
            '&:hover': { opacity: 1, backgroundColor: 'var(--bg-overlay)' },
          }}
        >
          {mermaidMode
            ? <DescriptionIcon sx={{ fontSize: '16px' }} />
            : <AccountTreeIcon sx={{ fontSize: '16px' }} />
          }
        </IconButton>
      </Tooltip>
    </Box>
  );
}

export default PreviewPane;
