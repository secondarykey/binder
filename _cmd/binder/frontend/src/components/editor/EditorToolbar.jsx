import { useRef } from "react";
import { Container, IconButton, ToggleButton, Tooltip } from "@mui/material";
import { useTranslation } from 'react-i18next';

import { ToolbarDivider, OutlineButton, SnippetButton, IdInsertButton, AlertsButton, EditorMoreButton, ToolbarOverflowButton } from "./ToolbarMenus.jsx";
import { useToolbarOverflow } from "./toolbar-overflow.js";
import { ALERT_TYPES } from "@shared/editor/alerts";

import FormatBoldIcon from '@mui/icons-material/FormatBold';
import FormatItalicIcon from '@mui/icons-material/FormatItalic';
import CodeIcon from '@mui/icons-material/Code';
import FormatStrikethroughIcon from '@mui/icons-material/FormatStrikethrough';
import FormatQuoteIcon from '@mui/icons-material/FormatQuote';
import FormatListBulletedIcon from '@mui/icons-material/FormatListBulleted';
import FormatListNumberedIcon from '@mui/icons-material/FormatListNumbered';
import WrapTextIcon from '@mui/icons-material/WrapText';
import VisibilityIcon from '@mui/icons-material/Visibility';
import TableChartIcon from '@mui/icons-material/TableChart';
import TocIcon from '@mui/icons-material/Toc';
import PlaylistAddIcon from '@mui/icons-material/PlaylistAdd';
import NewLabelIcon from '@mui/icons-material/NewLabel';
import AnnouncementOutlinedIcon from '@mui/icons-material/AnnouncementOutlined';

// 隠れたボタンのメニューに並べるときのアイコンの見た目
const menuIconSx = { fontSize: '14px', mr: 1, verticalAlign: 'middle' };

/**
 * 表示の切り替え（行番号・折り返し・プレビュー）のトグル。
 * gap は右隣のトグルとの間を空けるか。overflowKey は幅に収まらず隠れたときの印（toolbar-overflow.js）。
 */
function ToolbarToggle({ title, value, selected, onChange, gap, overflowKey, children }) {
  return (
    <Tooltip title={title} placement="bottom">
      <ToggleButton
        value={value}
        data-overflow-key={overflowKey}
        selected={selected}
        size="small"
        onChange={onChange}
        sx={{
          border: 'none',
          borderRadius: '4px',
          padding: '4px',
          color: selected ? 'var(--text-primary)' : 'var(--text-muted)',
          '&.Mui-selected': {
            backgroundColor: 'rgba(255,255,255,0.08)',
            color: 'var(--text-primary)',
            '&:hover': { backgroundColor: 'rgba(255,255,255,0.14)' },
          },
          '&:hover': { backgroundColor: 'rgba(255,255,255,0.06)' },
          ...(gap ? { mr: '2px' } : {}),
        }}
      >
        {children}
      </ToggleButton>
    </Tooltip>
  );
}

/**
 * 選んだ文字を記号で挟む・行頭に付けるボタン。
 * onMouseDown の preventDefault で、フォーカスと選択範囲を textarea に残す。
 * label は aria-label と、幅に収まらず隠れたときの印（data-overflow-key）を兼ねる。
 *
 * @param {{label: string, title: string, Icon: any, onClick: () => void}} item
 */
function FormatButton({ item }) {
  const { label, title, Icon, onClick } = item;
  return (
    <Tooltip title={title} placement="bottom">
      <IconButton size="small" edge="start" color="inherit" aria-label={label} data-overflow-key={label} sx={{ mr: 2 }} onMouseDown={(e) => e.preventDefault()} onClick={onClick} className="editorBtn">
        <Icon fontSize="small" />
      </IconButton>
    </Tooltip>
  );
}

/**
 * テキスト編集エリアの上に出すツールバー。
 * 左: 行番号 / アウトライン / スニペット / ID 挿入 / 書式 / 囲み / 表の編集
 * 右: 折り返し / プレビュー表示 / その他メニュー
 *
 * 状態は持たない（メニューの開閉は ToolbarMenus の各部品が持つ）。
 * 何をするかはすべてエディタ本体（Component.jsx）から受け取る。
 *
 * 左のボタンが幅に収まらないときは、収まらないものを隠し、隠れた場所に出す「»」のメニューに並べる
 * （右の並びは常に見える）。どれが隠れたかは toolbar-overflow.js が測る。
 *
 * @param {boolean} isNote ノートを編集しているか（書式・アウトラインはノートだけ）
 * @param {boolean} canDownload テキストをダウンロードできるか（ノート・ダイアグラム）
 * @param {(s: string, e?: string) => void} onInsert 選択を s と e で挟む（e が無ければ各行の頭に s）
 * @param {() => void} onBulletList 選んでいる行を箇条書きにする（すべて箇条書きなら外す）
 * @param {boolean} readOnly 読み取り専用で開いているか。本文に入れるもの（スニペット・ID・書式・囲み・表）と
 *   外部エディタは出さない（行番号・アウトライン・折り返し・プレビュー・フォント・ダウンロードは使える）
 */
function EditorToolbar({
  isNote, canDownload, readOnly = false,
  showLineNumbers, onToggleLineNumbers,
  wordWrap, onToggleWordWrap,
  viewer, onToggleViewer,
  text, cursorLineRef, onJumpToLine,
  snippets, onInsertSnippet,
  currentId, onInsertId, onError,
  onInsert, onBulletList,
  alertsAvailable, onInsertAlert,
  onTableEdit,
  onFontDialog, onRunEditor, onDownloadRaw, onDownloadExpanded,
}) {
  const { t } = useTranslation();
  const overflow = useToolbarOverflow();
  // 隠れたメニュー付きのボタン（アウトライン・スニペット・ID 挿入）を「»」のメニューから開くため
  const outlineRef = useRef(null);
  const snippetRef = useRef(null);
  const idRef = useRef(null);

  const lineNumberTitle = showLineNumbers ? t("editor.lineNumberOn") : t("editor.lineNumberOff");

  // 書式ボタン（ツールバーと「»」のメニューで同じものを使う）
  const formats = {
    bold: { label: "bold", title: `${t("editor.bold")} (Ctrl+B)`, Icon: FormatBoldIcon, onClick: () => onInsert("**", "**") },
    italic: { label: "italic", title: `${t("editor.italic")} (Ctrl+I)`, Icon: FormatItalicIcon, onClick: () => onInsert("*", "*") },
    strike: { label: "strike", title: t("editor.strikethrough"), Icon: FormatStrikethroughIcon, onClick: () => onInsert("~~", "~~") },
    code: { label: "code", title: t("editor.codeBlock"), Icon: CodeIcon, onClick: () => onInsert("\n```\n", "\n```\n") },
    quote: { label: "quote", title: t("editor.quote"), Icon: FormatQuoteIcon, onClick: () => onInsert("> ") },
    bullet: { label: "bullet-list", title: t("editor.bulletList"), Icon: FormatListBulletedIcon, onClick: onBulletList },
    table: { label: "table-edit", title: t("editor.tableEdit"), Icon: TableChartIcon, onClick: onTableEdit },
  };
  const formatItem = (f) => ({ key: f.label, label: f.title, icon: <f.Icon sx={menuIconSx} />, onClick: f.onClick });
  const showFormats = isNote && !readOnly;

  // 左のボタンを並びの順に。隠れたもの（overflow.hidden）だけを「»」のメニューに出す
  const leftItems = [
    { key: "lineNumbers", label: lineNumberTitle, icon: <FormatListNumberedIcon sx={menuIconSx} />, onClick: () => onToggleLineNumbers() },
    isNote && { key: "outline", label: t("editor.outline"), icon: <TocIcon sx={menuIconSx} />, onClick: (el) => outlineRef.current?.open(el) },
    !readOnly && snippets.length > 0 && { key: "snippet", label: t("editor.insertSnippet"), icon: <PlaylistAddIcon sx={menuIconSx} />, onClick: (el) => snippetRef.current?.open(el) },
    !readOnly && { key: "insert-id", label: t("editor.insertId"), icon: <NewLabelIcon sx={menuIconSx} />, onClick: (el) => idRef.current?.open(el) },
    ...(showFormats ? [formats.bold, formats.italic, formats.strike, formats.code, formats.quote, formats.bullet].map(formatItem) : []),
    showFormats && alertsAvailable && {
      key: "alerts", label: t("editor.alerts"), icon: <AnnouncementOutlinedIcon sx={menuIconSx} />,
      items: ALERT_TYPES.map((a) => ({ key: a.type, label: `${a.icon} ${a.type}`, onClick: () => onInsertAlert(a.type) })),
    },
    showFormats && formatItem(formats.table),
  ].filter(Boolean);
  const overflowItems = leftItems.filter((i) => overflow.hidden.includes(i.key));

  return (
    <Container id="editorMenu">
      <Container className="buttonBarLeft" ref={overflow.ref}>

        {/** 行番号表示トグル */}
        <ToolbarToggle title={lineNumberTitle} overflowKey="lineNumbers"
          value="lineNumbers" selected={showLineNumbers} onChange={onToggleLineNumbers} gap>
          <FormatListNumberedIcon sx={{ fontSize: '16px' }} />
        </ToolbarToggle>

        {/** アウトライン（ノート編集時のみ表示） */}
        {isNote && <OutlineButton text={text} cursorLineRef={cursorLineRef} onJump={onJumpToLine} openerRef={outlineRef} />}

        {!readOnly && <>
        {/** スニペット挿入 */}
        <SnippetButton snippets={snippets} onInsert={onInsertSnippet} openerRef={snippetRef} />

        {/** ID挿入 */}
        <IdInsertButton currentId={currentId} onInsert={onInsertId} onError={onError} openerRef={idRef} />
        </>}

        {/** マークダウン書式ボタン（ノート編集時のみ表示） */}
        {showFormats && <>
          <ToolbarDivider />

          <FormatButton item={formats.bold} />
          <FormatButton item={formats.italic} />
          <FormatButton item={formats.strike} />
          <FormatButton item={formats.code} />
          <FormatButton item={formats.quote} />
          <FormatButton item={formats.bullet} />

          {/** 囲み（GitHub Alerts プラグインが効いているときだけ） */}
          {alertsAvailable && <AlertsButton onInsert={onInsertAlert} />}

          <ToolbarDivider />

          {/** テーブル編集 */}
          <FormatButton item={formats.table} />
        </>}

        {/** 隠れたボタンのメニュー（隠れた場所に出す） */}
        <ToolbarOverflowButton items={overflowItems} left={overflow.left} />

      </Container>

      <Container className="buttonBarRight">

        {/** テキスト折り返しトグル */}
        <ToolbarToggle title={wordWrap ? t("editor.wordWrapOn") : t("editor.wordWrapOff")}
          value="wordWrap" selected={wordWrap} onChange={onToggleWordWrap} gap>
          <WrapTextIcon sx={{ fontSize: '16px' }} />
        </ToolbarToggle>

        {/** プレビュー表示トグル */}
        <ToolbarToggle title={viewer ? t("editor.previewOn") : t("editor.previewOff")}
          value="viewer" selected={viewer} onChange={onToggleViewer}>
          <VisibilityIcon sx={{ fontSize: '16px' }} />
        </ToolbarToggle>

        <ToolbarDivider />

        {/** その他メニュー */}
        <EditorMoreButton canDownload={canDownload}
          onFontDialog={onFontDialog} onRunEditor={readOnly ? undefined : onRunEditor}
          onDownloadRaw={onDownloadRaw} onDownloadExpanded={onDownloadExpanded} />

      </Container>
    </Container>
  );
}

export default EditorToolbar;
