import { useEffect, useRef, useState, forwardRef, useContext, useImperativeHandle } from 'react';
import { useNavigate } from 'react-router';

import {
  Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle,
  IconButton, List, ListSubheader, ListItemButton, ListItemIcon, ListItemText,
  Checkbox, Menu, MenuItem, Tooltip, Divider,
} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import UnpublishedIcon from '@mui/icons-material/Unpublished';
import SyncIcon from '@mui/icons-material/Sync';

import {
  GetUnpublishedTree, GetPublishedNotesByTemplate, GetPublishedTree,
  OpenNote, GetUnpublishedRefs, GenerateAll, UnpublishAll,
} from '../../bindings/binder/api/app';

import Marked from '../components/editor/engines/Marked';

import Event, { EventContext, useEventListener } from '../Event';
import { useDialogMessage } from './components/DialogError';
import { ActionButton } from './components/ActionButton';
import { usePublishRefsDialog } from './PublishRefsDialog';
import "../language";
import { useTranslation } from 'react-i18next';
import { publishWarningMessage } from "../publish-warning";
import { renderPublishItem, publishCommentLines } from "../publish-items";
import { Phase, withPublishProgress } from "../publish-progress";

/**
 * 未公開一覧
 * ModifiedMenu と同じ構造で Note/Diagram/Asset を表示し、
 * PublishGenerate イベントを受け取ったら選択済みファイルを順次 Generate する。
 *
 * onGenerated が指定された場合は Generate 完了時に閉じずにそれを呼ぶ。
 * 生成した公開データを続けて送信できるようにするため（PublishModal の送信タブへの誘導）。
 */
function UnpublishedMenu({ date: dateProp, template, filterIds, onNavigate, onClose, onGenerated, ...props }) {

  const evt = useContext(EventContext);
  const { showError, showWarning } = useDialogMessage();
  const {t} = useTranslation();
  const nav = useNavigate();

  // コンテキストメニュー
  const [contextMenu, setContextMenu] = useState({ open: false, x: 0, y: 0, leaf: null });

  const handleContextMenu = (e, leaf) => {
    e.preventDefault();
    setContextMenu({ open: true, x: e.clientX, y: e.clientY, leaf });
  };

  const openItem = (leaf) => {
    if (!leaf) return;
    const path = leaf.type === 'asset' ? `/editor/assets/${leaf.id}` : `/editor/${leaf.type}/${leaf.id}`;
    if (onClose) onClose();
    nav(path);
    evt.selectTreeNode(leaf.id);
  };

  const handleOpenItem = () => {
    const leaf = contextMenu.leaf;
    setContextMenu({ open: false, x: 0, y: 0, leaf: null });
    openItem(leaf);
  };

  const [notes, setNotes] = useState([]);
  const [diagrams, setDiagrams] = useState([]);
  const [assets, setAssets] = useState([]);
  const [layers, setLayers] = useState([]);
  const [errorDlg, setErrorDlg] = useState({ open: false, names: [] });
  const [unpublishAllConfirm, setUnpublishAllConfirm] = useState(false);
  const [regenerateAllConfirm, setRegenerateAllConfirm] = useState(false);

  const doUnpublishAll = () => {
    setUnpublishAllConfirm(false);
    UnpublishAll().then(() => {
      evt.reloadUnpublished();
      loadTree();
      evt.showSuccessMessage(t("tree.unpublishAll"));
    }).catch((err) => {
      showError(err);
    });
  };

  const doRegenerateAll = async () => {
    setRegenerateAllConfirm(false);
    let tree;
    try {
      tree = await GetPublishedTree();
    } catch (err) {
      showError(err);
      return;
    }

    const data = tree?.data ?? [];
    const all = [];
    data.forEach((leaf) => {
      (leaf.children ?? []).forEach((l) => all.push(l));
    });

    if (all.length === 0) {
      showWarning(t("tree.regenerateAllEmpty"));
      return;
    }

    evt.raise(Event.PublishProgress, { running: true, phase: Phase.Render, current: 0, total: all.length });

    const items = [];
    const errors = [];
    for (let i = 0; i < all.length; i++) {
      const leaf = all[i];
      try {
        items.push(await renderPublishItem(leaf));
      } catch (err) {
        errors.push(leaf.name);
      }
      evt.raise(Event.PublishProgress, { running: true, phase: Phase.Render, current: i + 1, total: all.length });
    }

    let generateOk = true;
    let genWarnings = [];
    if (items.length > 0) {
      try {
        genWarnings = await withPublishProgress(evt, () => GenerateAll(items, "Regenerate All")) || [];
      } catch (err) {
        generateOk = false;
        evt.showErrorMessage(err);
      }
    }

    evt.raise(Event.PublishProgress, { running: false, current: all.length, total: all.length });

    // 一括出力もノート分は marked を通すため、エンジン／プラグインが効いていない状態で
    // 記録してしまったことに気付けるようにする。
    const pluginWarnings = items.some(i => i.mode === "note") ? Marked.getWarnings(t) : [];

    if (errors.length > 0) {
      setErrorDlg({ open: true, names: errors });
      setTimeout(() => { loadTree(); }, 800);
    } else if (generateOk) {
      if (pluginWarnings.length > 0) {
        evt.showWarningMessage(t("plugin.warn.published", { count: pluginWarnings.length }));
      } else if (genWarnings.length > 0) {
        evt.showWarningMessage(publishWarningMessage(t, genWarnings));
      } else {
        evt.showSuccessMessage(t("tree.regenerateAll"));
      }
      setTimeout(() => { loadTree(); }, 800);
    } else {
      setTimeout(() => { loadTree(); }, 800);
    }
  };

  const noteRef = useRef(null);
  const diagramRef = useRef(null);
  const assetRef = useRef(null);
  const layerRef = useRef(null);

  const loadTree = () => {
    if (template) {
      // テンプレート一括公開モード: 公開済みノートのみ取得
      GetPublishedNotesByTemplate(template.id).then((leaves) => {
        const noteLeaves = (leaves ?? []).map(l => ({ ...l, type: "note" }));
        setNotes(noteLeaves);
        setDiagrams([]);
        setAssets([]);
        const comment = t("template.batchPublishComment", { name: template.name });
        evt.raise(Event.PublishComment, comment);
      }).catch((err) => {
        showError(err);
      });
      return;
    }

    GetUnpublishedTree().then((tree) => {

      const data = tree.data ?? [];
      var comment = "Generate:";

      const filterLeafs = (leafs) => filterIds ? leafs.filter((l) => filterIds.has(l.id)) : leafs;

      const writeComment = (prefix, children) => {
        if (children.length === 0) return;
        comment += "\n  " + prefix + ":";
        children.forEach((l) => { comment += "\n    " + l.name; });
      };

      data.forEach((leaf) => {
        const leafs = filterLeafs(leaf.children ?? []);
        if (leaf.id === "DIR_Note") {
          setNotes(leafs);
          writeComment("Note", leafs);
        } else if (leaf.id === "DIR_Diagram") {
          setDiagrams(leafs);
          writeComment("Diagram", leafs);
        } else if (leaf.id === "DIR_Asset") {
          setAssets(leafs);
          writeComment("Asset", leafs);
        } else if (leaf.id === "DIR_Layer") {
          setLayers(leafs);
          writeComment("Layer", leafs);
        }
      });

      evt.raise(Event.PublishComment, comment);

    }).catch((err) => {
      showError(err);
    });
  };

  // 参照先を一緒に公開するかを聞くダイアログ
  const [publishRefsDialog, askPublishRefs] = usePublishRefsDialog();

  /**
   * 選んだノートが参照している、まだ公開していない図・アセット・レイヤーのうち、選ばれていないものを返す。
   * 調べられなかったノートは飛ばす（公開時の警告で知らせる）。
   */
  const unselectedRefs = async (selected) => {
    const ids = new Set(selected.map((l) => l.id));
    const found = new Map();
    for (const leaf of selected) {
      if (leaf.type !== "note") continue;
      try {
        const text = await OpenNote(leaf.id);
        const refs = await GetUnpublishedRefs(leaf.id, text) ?? [];
        refs.forEach((r) => {
          if (!ids.has(r.id) && !found.has(r.id)) found.set(r.id, r);
        });
      } catch (err) {
        // 公開は止めない
      }
    }
    return [...found.values()];
  };

  // GenerateForm からの Generate 実行イベント
  useEventListener(Event.PublishGenerate, async (comment) => {

    const selected = [
      ...(noteRef.current?.checked() ?? []),
      ...(diagramRef.current?.checked() ?? []),
      ...(assetRef.current?.checked() ?? []),
      ...(layerRef.current?.checked() ?? []),
    ];

    if (selected.length === 0) {
      showWarning(t("publishModal.noFilesSelected"));
      return;
    }

    // 選んだノートが参照している、まだ公開していない図・アセット・レイヤーのうち、
    // 一覧で選ばれていないもの（チェックを外した・下層公開で範囲の外にある等）を一緒に公開するか聞く
    const extra = await unselectedRefs(selected);
    if (extra.length > 0) {
      const chosen = await askPublishRefs(extra);
      if (chosen === null) return;
      selected.push(...chosen);
    }

    const total = selected.length;
    evt.raise(Event.PublishProgress, { running: true, phase: Phase.Render, current: 0, total });

    // 各アイテムをレンダリングして items 配列に積む（レンダリング失敗分は errors に記録）
    const items = [];
    const errors = [];
    for (let i = 0; i < selected.length; i++) {
      const leaf = selected[i];
      try {
        items.push(await renderPublishItem(leaf));
      } catch (err) {
        errors.push(leaf.name);
      }
      evt.raise(Event.PublishProgress, { running: true, phase: Phase.Render, current: i + 1, total });
    }

    // 一緒に公開する参照先を記録のメッセージに足す
    const added = selected.filter((l) => extra.some((r) => r.id === l.id));
    if (added.length > 0) {
      comment += publishCommentLines(added);
    }

    // レンダリングに成功したアイテムを1回のコミットにまとめて公開
    let generateOk = true;
    let genWarnings = [];
    if (items.length > 0) {
      try {
        genWarnings = await withPublishProgress(evt, () => GenerateAll(items, comment)) || [];
      } catch (err) {
        generateOk = false;
        evt.showErrorMessage(err);
      }
    }

    evt.raise(Event.PublishProgress, { running: false, current: total, total });

    if (errors.length > 0) {
      setErrorDlg({ open: true, names: errors });
      setTimeout(() => { loadTree(); }, 800);
    } else if (!generateOk) {
      setTimeout(() => { loadTree(); }, 800);
    } else {
      // 未公開データを参照したまま公開した場合は成功ではなく警告を出す
      const done = () => {
        if (genWarnings.length > 0) {
          evt.showWarningMessage(publishWarningMessage(t, genWarnings));
        } else {
          evt.showSuccessMessage(t("publishModal.generateSuccess"));
        }
      };
      if (onGenerated) {
        // 続けて送信できるよう閉じずに残す。一覧は空になるので取り直す
        done();
        setTimeout(() => { loadTree(); }, 800);
        onGenerated();
      } else if (onClose) {
        done();
        onClose();
      } else {
        done();
        setTimeout(() => { loadTree(); }, 800);
      }
    }
  });

  useEffect(() => {
    loadTree();
  }, [dateProp]);

  return (<>
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
    <List dense disablePadding className='treeText'
      sx={{ flex: 1, overflowY: 'auto', overflowX: 'hidden' }}>
      <UnpublishedList name="Note"    data={notes}    onDoubleClick={(e, leaf) => openItem(leaf)} onContextMenu={handleContextMenu} ref={noteRef} />
      <UnpublishedList name="Diagram" data={diagrams} onDoubleClick={(e, leaf) => openItem(leaf)} onContextMenu={handleContextMenu} ref={diagramRef} />
      <UnpublishedList name="Asset"   data={assets}   onDoubleClick={(e, leaf) => openItem(leaf)} onContextMenu={handleContextMenu} ref={assetRef} />
      <UnpublishedList name="Layer"   data={layers}   onDoubleClick={(e, leaf) => openItem(leaf)} onContextMenu={handleContextMenu} ref={layerRef} />
    </List>
    {!template && <>
      <Divider />
      <ListItemButton
        style={{ maxHeight: '42px' }}
        onClick={() => setRegenerateAllConfirm(true)}
        sx={{ py: 0.5, flexShrink: 0, '&:hover': { backgroundColor: 'var(--selected-bg)' } }}
      >
        <ListItemIcon sx={{ minWidth: 28 }}>
          <SyncIcon sx={{ fontSize: '14px' }} />
        </ListItemIcon>
        <ListItemText primary={t("tree.regenerateAll")} primaryTypographyProps={{ fontSize: '0.8rem' }} />
      </ListItemButton>
      <ListItemButton
        style={{ maxHeight: '42px' }}
        onClick={() => setUnpublishAllConfirm(true)}
        sx={{ py: 0.5, color: 'var(--accent-red)', flexShrink: 0, '&:hover': { backgroundColor: 'var(--selected-bg)' } }}
      >
        <ListItemIcon sx={{ minWidth: 28 }}>
          <UnpublishedIcon sx={{ fontSize: '14px', color: 'var(--accent-red)' }} />
        </ListItemIcon>
        <ListItemText primary={t("tree.unpublishAll")} primaryTypographyProps={{ fontSize: '0.8rem' }} />
      </ListItemButton>
    </>}
    </div>

    {publishRefsDialog}

    <Menu open={contextMenu.open}
      onClose={() => setContextMenu({ open: false, x: 0, y: 0, leaf: null })}
      anchorReference="anchorPosition"
      anchorPosition={{ top: contextMenu.y, left: contextMenu.x }}>
      <MenuItem onClick={handleOpenItem}>{t("common.open")}</MenuItem>
    </Menu>

    <Dialog open={errorDlg.open} onClose={() => setErrorDlg({ open: false, names: [] })}>
      <DialogTitle>{t("publishModal.generateError")}</DialogTitle>
      <DialogContent>
        <DialogContentText className="messageTxt" sx={{ whiteSpace: 'pre-line' }}>
          {errorDlg.names.join("\n")}
        </DialogContentText>
      </DialogContent>
      <DialogActions>
        <ActionButton variant="cancel" label={t("common.close")} icon={<CloseIcon />} onClick={() => setErrorDlg({ open: false, names: [] })} />
      </DialogActions>
    </Dialog>

    {/** 全データ最新化確認ダイアログ */}
    <Dialog open={regenerateAllConfirm} onClose={() => setRegenerateAllConfirm(false)}>
      <DialogTitle>{t("tree.regenerateAllConfirmTitle")}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t("tree.regenerateAllConfirmMessage")}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <ActionButton variant="cancel" label={t("common.cancel")} icon={<CloseIcon />} onClick={() => setRegenerateAllConfirm(false)} />
        <ActionButton variant="confirm" label={t("tree.regenerateAll")} icon={<SyncIcon />} onClick={doRegenerateAll} />
      </DialogActions>
    </Dialog>

    {/** 全データ未公開確認ダイアログ */}
    <Dialog open={unpublishAllConfirm} onClose={() => setUnpublishAllConfirm(false)}>
      <DialogTitle>{t("tree.unpublishAllConfirmTitle")}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t("tree.unpublishAllConfirmMessage")}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <ActionButton variant="cancel" label={t("common.cancel")} icon={<CloseIcon />} onClick={() => setUnpublishAllConfirm(false)} />
        <ActionButton variant="delete" label={t("tree.unpublishAll")} icon={<UnpublishedIcon />} onClick={doUnpublishAll} />
      </DialogActions>
    </Dialog>
  </>);
}

/**
 * セクション単位の一覧（チェックボックス付き）
 */
const UnpublishedList = forwardRef((props, ref) => {

  const [data, setData] = useState([]);
  const [all, setAll] = useState(false);

  const disabled = data.length === 0;

  useEffect(() => {
    const wk = props.data.map((leaf) => ({ ...leaf, checked: true }));
    setAll(props.data.length > 0);
    setData(wk);
  }, [props.data]);

  const checked = () => data.filter((v) => v.checked);

  useImperativeHandle(ref, () => ({ checked }), [data]);

  const handleChecked = (e, l) => {
    e.stopPropagation();
    e.preventDefault();
    setData(data.map((leaf) => leaf.id === l.id ? { ...leaf, checked: !leaf.checked } : leaf));
  };

  const handleCheckedAll = (e) => {
    e.stopPropagation();
    e.preventDefault();
    const ans = !all;
    setAll(ans);
    setData(data.map((leaf) => ({ ...leaf, checked: ans })));
  };

  return (<>
    <ListSubheader disableSticky
      sx={{
        display: 'flex', alignItems: 'center',
        lineHeight: '28px', pt: 0, pb: 0, pl: 0.5, pr: 0.5,
        fontSize: '0.7rem', fontWeight: 700, letterSpacing: '0.08em',
        textTransform: 'uppercase', opacity: 0.6,
        backgroundColor: 'var(--bg-overlay)', color: 'inherit',
      }}>
      <Checkbox
        size="small"
        checked={all}
        disabled={disabled}
        onClick={handleCheckedAll}
        sx={{ p: 0.5 }}
      />
      {props.name}
    </ListSubheader>

    {data.map((leaf) => (
      <ListItemButton key={leaf.id}
        sx={{
          pl: 2, py: 0.25, borderRadius: '2px',
          '&:hover': { backgroundColor: 'var(--selected-bg)' },
        }}
        onDoubleClick={(e) => props.onDoubleClick?.(e, leaf)}
        onContextMenu={(e) => props.onContextMenu?.(e, leaf)}>
        <ListItemIcon sx={{ minWidth: 32 }}>
          <Checkbox
            size="small"
            checked={leaf.checked}
            onClick={(e) => handleChecked(e, leaf)}
            sx={{ p: 0.5 }}
          />
        </ListItemIcon>
        <ListItemText
          primary={leaf.name}
          primaryTypographyProps={{ noWrap: true, fontSize: '0.875rem' }}
        />
      </ListItemButton>
    ))}
  </>);
});

export default UnpublishedMenu;
