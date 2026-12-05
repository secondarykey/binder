import { useEffect, useState, useContext } from 'react';
import { useNavigate, useParams } from 'react-router';

import {
  List, ListSubheader, ListItemButton, ListItemText,
  Typography, CircularProgress, Box, IconButton, Tooltip, Button,
  Menu, MenuItem, ListItemIcon, TextField,
  Dialog, DialogTitle, DialogContent, DialogContentText, DialogActions,
} from '@mui/material';
import HistoryIcon from '@mui/icons-material/History';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import AutoAwesomeIcon from '@mui/icons-material/AutoAwesome';
import MergeTypeIcon from '@mui/icons-material/MergeType';
import RestoreIcon from '@mui/icons-material/Restore';
import CloseIcon from '@mui/icons-material/Close';
import CleaningServicesIcon from '@mui/icons-material/CleaningServices';
import DeleteSweepIcon from '@mui/icons-material/DeleteSweep';

import { ActionButton } from '../dialogs/components/ActionButton';

import { Events, Window } from '@wailsio/runtime';

import { GetOverallHistory, GetOverallHistoryByPath, GetModifiedIds, RestoreToCommit, RestoreToCommitByPath, GetCleanupInfo, SquashHistory, RunGC } from '../../bindings/binder/api/app';

import { EventContext } from '../Event';
import { useBinderReadOnly } from '../readOnly';
import { isWork, isMergeWork, selectionOf, restoreTargetOf, restoreTextKeys } from './historyWork';
import "../language";
import { useTranslation } from 'react-i18next';

const PAGE_SIZE = 10;

const rowSx = {
  py: 0.5, borderRadius: '2px',
  '&.Mui-selected': { backgroundColor: 'var(--selected-bg)', color: 'inherit' },
  '&.Mui-selected:hover': { backgroundColor: 'var(--selected-bg)', color: 'inherit' },
};
const primaryProps = { noWrap: true, fontSize: '0.875rem' };
const secondaryProps = { component: 'span', fontSize: '0.75rem', color: 'var(--text-disabled)' };

/** 1 行目と、その下に左右へ分けた 2 つの文 */
function rowText(primary, left, right) {
  return (
    <ListItemText
      sx={{ my: 0 }}
      primary={primary}
      secondary={
        <span style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <span>{left}</span>
          <span style={{ fontFamily: 'monospace', flexShrink: 0, marginLeft: '8px' }}>{right}</span>
        </span>
      }
      primaryTypographyProps={primaryProps}
      secondaryTypographyProps={secondaryProps}
    />
  );
}

/** 記録 1 つの行。indent なら作業の中の記録 */
function CommitRow({ entry, selected, onClick, onContextMenu, formatDate, indent }) {
  return (
    <Tooltip
      title={<span style={{ whiteSpace: 'pre-wrap' }}>{entry.message.trim()}</span>}
      placement="right"
      enterDelay={600}
      arrow
    >
      <ListItemButton
        selected={entry.hash === selected}
        sx={{ ...rowSx, pl: indent ? 5 : 2 }}
        onClick={() => onClick(entry)}
        onContextMenu={(e) => onContextMenu(e, entry)}>
        {rowText(entry.message.split('\n')[0], formatDate(entry.when), entry.hash.slice(0, 7))}
      </ListItemButton>
    </Tooltip>
  );
}

/**
 * 作業の行（_docs/ai-editing.md の穴 4）。同じ作業の記録をまとめ、最初は畳んでおく。
 * 選ぶと作業全体で変わったファイル、右クリックで「この作業の前に戻す」。広げた中の記録は今までの記録の行と同じ
 */
function WorkRow({ entry, open, selected, onToggle, onClick, onContextMenu, formatDate, t }) {
  const commits = entry.commits ?? [];
  const oldest = commits[commits.length - 1] ?? entry;
  const span = oldest.hash === entry.hash
    ? formatDate(entry.when)
    : `${formatDate(oldest.when)} – ${formatDate(entry.when)}`;
  return (
    <>
      <Tooltip
        title={<span style={{ whiteSpace: 'pre-wrap' }}>{entry.message.trim()}</span>}
        placement="right"
        enterDelay={600}
        arrow
      >
        <ListItemButton
          selected={selectionOf(entry) === selected}
          sx={{ ...rowSx, pl: 0.5 }}
          onClick={() => onClick(entry)}
          onContextMenu={(e) => onContextMenu(e, entry)}>
          <IconButton
            size="small"
            aria-expanded={open}
            onClick={(e) => { e.stopPropagation(); onToggle(); }}
            sx={{ p: 0.25, mr: 0.25, color: 'var(--text-disabled)', '&:hover': { color: 'var(--text-primary)' } }}>
            {open ? <ExpandMoreIcon fontSize="small" /> : <ChevronRightIcon fontSize="small" />}
          </IconButton>
          {/* AI の作業は左メニューの AI アシスタントと同じアイコン、人の取り込みは取り込みのアイコン */}
          {isMergeWork(entry)
            ? <MergeTypeIcon data-testid="work-merge" sx={{ fontSize: '1rem', mr: 0.75, color: 'var(--text-muted)' }} />
            : <AutoAwesomeIcon data-testid="work-agent" sx={{ fontSize: '1rem', mr: 0.75, color: 'var(--text-muted)' }} />}
          {rowText(entry.message.split('\n')[0], span, t('overallHistory.workCount', { count: commits.length }))}
        </ListItemButton>
      </Tooltip>
      {open && commits.map((c) => (
        <CommitRow
          key={c.hash}
          entry={c}
          selected={selected}
          onClick={onClick}
          onContextMenu={onContextMenu}
          formatDate={formatDate}
          indent
        />
      ))}
    </>
  );
}

/**
 * 全体履歴 コミット一覧
 * @param {{ binderPath?: string, selectedHash?: string, onSelect?: (hash: string) => void, onClose?: () => void }} props
 *   - selectedHash / onSelect / onClose が指定された場合は react-router を使わずコールバックで動作（モーダル統合用）
 *   - 未指定の場合は従来通り react-router で動作（OverallHistoryApp ウィンドウ用）
 */
function OverallHistoryMenu({ binderPath, selectedHash: selectedHashProp, onSelect, onClose }) {

  const evt = useContext(EventContext);
  // 読み取り専用では、記録に戻す・履歴の整理・不要データの削除をしない
  const readOnly = useBinderReadOnly(binderPath);
  const { hash: routerHash } = useParams();
  const nav = useNavigate();
  const { t } = useTranslation();

  // モーダルモード（onSelect あり）か否かで hash の取得元を切り替える
  const hash = onSelect !== undefined ? (selectedHashProp ?? null) : routerHash;

  const [entries, setEntries] = useState([]);
  const [hasMore, setHasMore] = useState(false);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(false);

  // コンテキストメニュー用
  const [ctxMenu, setCtxMenu] = useState(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [restoreHash, setRestoreHash] = useState(null);
  // 確かめるダイアログの文（記録 1 つ・AI の作業・取り込みで変える。historyWork.js の restoreTextKeys）
  const [restoreKeys, setRestoreKeys] = useState(() => restoreTextKeys(null));

  // 広げている作業の件（作業の ID）。最初は畳んでおく
  const [expanded, setExpanded] = useState(() => new Set());
  const toggleExpanded = (work) => {
    setExpanded(prev => {
      const next = new Set(prev);
      if (next.has(work)) next.delete(work); else next.add(work);
      return next;
    });
  };

  // クリーンアップダイアログ用
  const [cleanupOpen, setCleanupOpen] = useState(false);
  const [cleanupDate, setCleanupDate] = useState('');
  const [cleanupInfo, setCleanupInfo] = useState(null);
  const [cleanupLoading, setCleanupLoading] = useState(false);

  // GC（リポジトリメンテナンス）用
  const [gcConfirmOpen, setGcConfirmOpen] = useState(false);
  const [gcLoading, setGcLoading] = useState(false);

  // 初回読み込み
  useEffect(() => {
    setEntries([]);
    setOffset(0);
    setHasMore(false);
    setLoading(true);
    const fetchHistory = binderPath
      ? GetOverallHistoryByPath(binderPath, PAGE_SIZE, 0)
      : GetOverallHistory(PAGE_SIZE, 0);
    fetchHistory.then((page) => {
      setEntries(page?.entries ?? []);
      setHasMore(page?.hasMore ?? false);
    }).catch((err) => {
      evt.showErrorMessage(err);
    }).finally(() => {
      setLoading(false);
    });
  }, []);

  // ページ追加読み込み
  useEffect(() => {
    if (offset === 0) return;
    setLoading(true);
    const fetchMore = binderPath
      ? GetOverallHistoryByPath(binderPath, PAGE_SIZE, offset)
      : GetOverallHistory(PAGE_SIZE, offset);
    fetchMore.then((page) => {
      setEntries(prev => [...prev, ...(page?.entries ?? [])]);
      setHasMore(page?.hasMore ?? false);
    }).catch((err) => {
      evt.showErrorMessage(err);
    }).finally(() => {
      setLoading(false);
    });
  }, [offset]);

  // 作業の件は「作業の前..いちばん新しい記録」を選ぶ（右側に作業全体で変わったファイルが出る。historyWork.js）
  const handleClick = (entry) => {
    const value = selectionOf(entry);
    if (onSelect) {
      // モーダルモード: コールバックで選択状態を親に通知（同じものをクリックで解除）
      onSelect(selectedHashProp === value ? null : value);
    } else {
      nav('/overall/detail/' + value);
    }
  };

  const handleContextMenu = (e, entry) => {
    e.preventDefault();
    // 右クリックのメニューは戻すことだけなので、読み取り専用では出さない。
    // バインダーの最初の記録から始まる作業は、その前が無いので出さない
    if (readOnly || !restoreTargetOf(entry)) return;
    setCtxMenu({ mouseX: e.clientX, mouseY: e.clientY, entry });
  };

  const handleCtxClose = () => setCtxMenu(null);

  // コンテキストメニューから復元を開始（作業の件なら作業の前の記録へ）
  const handleCtxRestore = () => {
    const entry = ctxMenu?.entry;
    handleCtxClose();
    if (!entry) return;
    const target = restoreTargetOf(entry);
    if (!target) return;
    setRestoreHash(target);
    setRestoreKeys(restoreTextKeys(entry));

    if (binderPath) {
      // ByPath モード: 未コミットチェック不要（バインダー未オープン）
      setConfirmOpen(true);
    } else {
      GetModifiedIds().then((ids) => {
        if ((ids ?? []).length > 0) {
          setConfirmOpen(true);
        } else {
          doRestore(target);
        }
      }).catch(() => {
        doRestore(target);
      });
    }
  };

  const doRestore = (targetHash) => {
    const restoreCall = binderPath
      ? RestoreToCommitByPath(binderPath, targetHash)
      : RestoreToCommit(targetHash);
    restoreCall.then((result) => {
      if (result?.status === 'success') {
        if (onClose) {
          // モーダルモード: ツリー更新してモーダルを閉じる
          if (result.address) evt.changeAddress(result.address);
          evt.refreshTree();
          onClose();
        } else {
          Events.Emit("binder:restored", { address: result.address });
          Window.Close();
        }
      } else {
        evt.showErrorMessage(result?.message || 'Restore failed');
      }
    }).catch((err) => {
      evt.showErrorMessage(err);
    });
  };

  const formatDate = (when) => {
    try {
      const d = new Date(when);
      return d.toLocaleDateString() + ' ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    } catch {
      return when;
    }
  };

  // サイズを読みやすい形式にフォーマット
  const formatSize = (bytes) => {
    if (bytes == null || bytes === 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    let i = 0;
    let size = bytes;
    while (size >= 1024 && i < units.length - 1) {
      size /= 1024;
      i++;
    }
    return size.toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
  };

  // --- クリーンアップ ---

  const handleOpenCleanup = () => {
    // デフォルト: 1ヶ月前
    const d = new Date();
    d.setMonth(d.getMonth() - 1);
    const dateStr = d.toISOString().split('T')[0];
    setCleanupDate(dateStr);
    setCleanupInfo(null);
    setCleanupOpen(true);
    fetchCleanupInfo(dateStr);
  };

  const fetchCleanupInfo = (dateStr) => {
    if (!dateStr) return;
    setCleanupLoading(true);
    const rfc3339 = dateStr + 'T00:00:00Z';
    GetCleanupInfo(rfc3339).then((info) => {
      setCleanupInfo(info);
    }).catch((err) => {
      setCleanupInfo(null);
      evt.showErrorMessage(err);
    }).finally(() => {
      setCleanupLoading(false);
    });
  };

  // --- GC（不要オブジェクト削除）---
  // 履歴を書き換えないため、クリーンアップと違いウィンドウを閉じる必要はない
  const handleRunGC = () => {
    setGcConfirmOpen(false);
    setGcLoading(true);
    RunGC().then((result) => {
      const before = formatSize(result.beforeSize);
      const after = formatSize(result.afterSize);
      evt.showSuccessMessage(t('overallHistory.gcComplete', { before, after }));
    }).catch((err) => {
      evt.showErrorMessage(err);
    }).finally(() => {
      setGcLoading(false);
    });
  };

  const handleCleanupDateChange = (e) => {
    const val = e.target.value;
    setCleanupDate(val);
    fetchCleanupInfo(val);
  };

  const doSquashHistory = () => {
    if (!cleanupDate) return;
    setCleanupLoading(true);
    const rfc3339 = cleanupDate + 'T00:00:00Z';
    SquashHistory(rfc3339).then((result) => {
      if (result?.status === 'success') {
        const before = formatSize(result.beforeSize);
        const after = formatSize(result.afterSize);
        setCleanupOpen(false);
        evt.showSuccessMessage(t('overallHistory.cleanupComplete', { before, after }));
        setTimeout(() => {
          if (onClose) {
            evt.refreshTree();
            onClose();
          } else {
            Events.Emit("binder:restored", { address: result.address });
            Window.Close();
          }
        }, 2000);
      } else {
        evt.showErrorMessage(result?.message || 'Cleanup failed');
      }
    }).catch((err) => {
      evt.showErrorMessage(err);
    }).finally(() => {
      setCleanupLoading(false);
    });
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
    <List dense disablePadding className="treeText" sx={{ flex: 1, overflowY: 'auto', overflowX: 'hidden' }}>

      <ListSubheader disableSticky sx={{
        lineHeight: '28px', pt: 0, pb: 0, pl: 1, pr: 0.5,
        fontSize: '0.7rem', fontWeight: 700, letterSpacing: '0.08em',
        textTransform: 'uppercase', opacity: 0.6,
        backgroundColor: 'var(--bg-overlay)', color: 'inherit',
        display: 'flex', alignItems: 'center', gap: '4px',
      }}>
        <HistoryIcon sx={{ fontSize: '0.9rem' }} />
        Commits
      </ListSubheader>

      {loading && entries.length === 0 && (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}>
          <CircularProgress size={20} thickness={4} sx={{ color: 'var(--text-disabled)' }} />
        </Box>
      )}

      {!loading && entries.length === 0 && (
        <Typography variant="caption" sx={{ display: 'block', pl: 2, py: 1, opacity: 0.5 }}>
          No history found
        </Typography>
      )}

      {entries.map((entry) => isWork(entry) ? (
        <WorkRow
          key={entry.hash}
          entry={entry}
          open={expanded.has(entry.work)}
          selected={hash}
          onToggle={() => toggleExpanded(entry.work)}
          onClick={handleClick}
          onContextMenu={handleContextMenu}
          formatDate={formatDate}
          t={t}
        />
      ) : (
        <CommitRow
          key={entry.hash}
          entry={entry}
          selected={hash}
          onClick={handleClick}
          onContextMenu={handleContextMenu}
          formatDate={formatDate}
        />
      ))}

      {loading && entries.length > 0 && (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 1 }}>
          <CircularProgress size={20} thickness={4} sx={{ color: 'var(--text-disabled)' }} />
        </Box>
      )}

      {!loading && hasMore && (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 0.5 }}>
          <Button
            startIcon={<ExpandMoreIcon fontSize="small" />}
            onClick={() => setOffset(prev => prev + PAGE_SIZE)}
            size="small"
            sx={{ color: 'var(--text-disabled)', '&:hover': { color: 'var(--text-primary)' } }}
          >
            {t('history.loadMore')}
          </Button>
        </Box>
      )}

    </List>

    {/* リポジトリメンテナンス（ByPath モード・読み取り専用では非表示・下部固定） */}
    {!binderPath && !readOnly && !loading && entries.length > 0 && (
      <Box sx={{ display: 'flex', justifyContent: 'center', gap: 1, py: 1, borderTop: '1px solid var(--border-color)', flexShrink: 0 }}>
        <Button
          startIcon={<CleaningServicesIcon fontSize="small" />}
          onClick={handleOpenCleanup}
          size="small"
          sx={{ color: 'var(--text-disabled)', '&:hover': { color: 'var(--text-primary)' } }}
        >
          {t('overallHistory.cleanup')}
        </Button>
        <Button
          startIcon={gcLoading ? <CircularProgress size={14} /> : <DeleteSweepIcon fontSize="small" />}
          onClick={() => setGcConfirmOpen(true)}
          disabled={gcLoading}
          size="small"
          sx={{ color: 'var(--text-disabled)', '&:hover': { color: 'var(--text-primary)' } }}
        >
          {t('overallHistory.gc')}
        </Button>
      </Box>
    )}

    {/* 右クリックコンテキストメニュー */}
    <Menu
      open={ctxMenu !== null}
      onClose={handleCtxClose}
      anchorReference="anchorPosition"
      anchorPosition={ctxMenu ? { top: ctxMenu.mouseY, left: ctxMenu.mouseX } : undefined}
      slotProps={{ paper: { sx: { backgroundColor: 'var(--bg-overlay)', color: 'var(--text-primary)', minWidth: 180 } } }}
    >
      <MenuItem onClick={handleCtxRestore} dense sx={{ fontSize: '0.875rem' }}>
        <ListItemIcon sx={{ minWidth: 32 }}>
          <RestoreIcon fontSize="small" sx={{ color: 'var(--text-primary)' }} />
        </ListItemIcon>
        {t(restoreTextKeys(ctxMenu?.entry).menu)}
      </MenuItem>
    </Menu>

    {/* 未コミット変更がある場合の確認ダイアログ */}
    <Dialog open={confirmOpen} onClose={() => setConfirmOpen(false)}>
      <DialogTitle>{t(restoreKeys.title)}</DialogTitle>
      <DialogContent>
        <DialogContentText>
          {t(restoreKeys.warning)}
        </DialogContentText>
      </DialogContent>
      <DialogActions>
        <ActionButton variant="cancel" label={t('common.cancel')} icon={<CloseIcon />} onClick={() => setConfirmOpen(false)} />
        <ActionButton variant="confirm" label={t('overallHistory.restore')} icon={<RestoreIcon />} onClick={() => { setConfirmOpen(false); doRestore(restoreHash); }} />
      </DialogActions>
    </Dialog>

    {/* クリーンアップ確認ダイアログ */}
    <Dialog open={cleanupOpen} onClose={() => setCleanupOpen(false)} maxWidth="sm" fullWidth>
      <DialogTitle>{t('overallHistory.cleanupTitle')}</DialogTitle>
      <DialogContent>
        <DialogContentText sx={{ mb: 2 }}>
          {t('overallHistory.cleanupDesc')}
        </DialogContentText>

        <TextField
          type="date"
          label={t('overallHistory.cleanupDateLabel')}
          value={cleanupDate}
          onChange={handleCleanupDateChange}
          size="small"
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
          sx={{ mb: 2 }}
        />

        {cleanupLoading && (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 1 }}>
            <CircularProgress size={20} thickness={4} />
          </Box>
        )}

        {cleanupInfo && !cleanupLoading && (
          <Box sx={{ p: 1.5, borderRadius: 1, backgroundColor: 'var(--bg-overlay)', fontSize: '0.875rem' }}>
            <Typography variant="body2" sx={{ mb: 0.5 }}>
              {t('overallHistory.cleanupStats', {
                total: cleanupInfo.totalCommits,
                squash: cleanupInfo.squashTarget,
                keep: cleanupInfo.keepTarget,
              })}
            </Typography>
            <Typography variant="body2" sx={{ mb: 0.5, opacity: 0.7 }}>
              {t('overallHistory.cleanupCurrentSize', {
                size: formatSize(cleanupInfo.objectsSize),
              })}
            </Typography>
            {cleanupInfo.squashTarget > 0 && (
              <Typography variant="body2" color="warning.main" sx={{ mt: 1, fontSize: '0.8rem' }}>
                {t('overallHistory.cleanupWarning')}
              </Typography>
            )}
          </Box>
        )}
      </DialogContent>
      <DialogActions>
        <ActionButton variant="confirm" label={t('overallHistory.cleanupConfirm')} icon={<CleaningServicesIcon />} onClick={doSquashHistory} disabled={cleanupLoading || !cleanupInfo || cleanupInfo.squashTarget === 0} />
      </DialogActions>
    </Dialog>

    {/* GC確認ダイアログ */}
    <Dialog open={gcConfirmOpen} onClose={() => setGcConfirmOpen(false)}>
      <DialogTitle>{t('overallHistory.gcTitle')}</DialogTitle>
      <DialogContent>
        <DialogContentText>
          {t('overallHistory.gcConfirmMessage')}
        </DialogContentText>
      </DialogContent>
      <DialogActions>
        <ActionButton variant="cancel" label={t('common.cancel')} icon={<CloseIcon />} onClick={() => setGcConfirmOpen(false)} />
        <ActionButton variant="confirm" label={t('overallHistory.gcRun')} icon={<DeleteSweepIcon />} onClick={handleRunGC} />
      </DialogActions>
    </Dialog>
    </Box>
  );
}

export default OverallHistoryMenu;
