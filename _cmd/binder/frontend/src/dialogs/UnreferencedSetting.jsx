import { useState, useEffect, useContext } from "react";
import { useNavigate, useLocation } from "react-router";

import {
  Box, CircularProgress, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle,
  IconButton, List, ListItemButton, ListItemIcon, ListItemText, Tooltip, Typography,
} from "@mui/material";
import DeleteIcon from '@mui/icons-material/Delete';
import RefreshIcon from '@mui/icons-material/Refresh';
import CloseIcon from '@mui/icons-material/Close';
import LockIcon from '@mui/icons-material/Lock';

import { GetUnreferenced, RemoveDiagram, RemoveAsset, RemoveLayer } from "../../bindings/binder/api/app";
import { EventContext } from "../Event";
import { useDialogMessage } from './components/DialogError';
import { useReadOnly } from '../readOnly';
import { ActionButton } from './components/ActionButton';
import "../language";
import { useTranslation } from 'react-i18next';

// エディタで開くパス（BinderTree の editorPath と同じ形）
const editorPath = (type, id) => "/editor/" + (type === 'asset' ? 'assets' : type) + "/" + id;

// 消したものを開いていたときに移る先（レイヤーはアセット、図・アセットはノートの下にある）
const parentPath = (item) => item.type === 'layer'
  ? editorPath('asset', item.parentId)
  : editorPath('note', item.parentId);

const remove = (item) =>
  item.type === 'diagram' ? RemoveDiagram(item.id) :
  item.type === 'layer'   ? RemoveLayer(item.id) :
                            RemoveAsset(item.id);

/**
 * どこからも参照されていない（浮いている）図・アセット・レイヤーの一覧
 * 名前を押すとエディタで開く。読み取り専用でなければ消せる
 */
function UnreferencedSetting({ onClose }) {

  const evt = useContext(EventContext);
  const { showError } = useDialogMessage();
  const { t } = useTranslation();
  const nav = useNavigate();
  const location = useLocation();
  const readOnly = useReadOnly();

  const [items, setItems] = useState(null);
  const [deleteTarget, setDeleteTarget] = useState(null);

  const load = () => {
    setItems(null);
    GetUnreferenced().then((list) => {
      setItems(list || []);
    }).catch((err) => {
      setItems([]);
      showError(err);
    });
  };

  useEffect(() => {
    load();
  }, []);

  const handleOpen = (item) => {
    nav(editorPath(item.type, item.id));
    evt.selectTreeNode(item.id);
    onClose?.();
  };

  const handleDeleteConfirm = () => {
    const item = deleteTarget;
    setDeleteTarget(null);
    if (!item) return;
    remove(item).then(() => {
      // 消したものを開いていたら置き場所を開く
      if (location.pathname === editorPath(item.type, item.id)) {
        nav(parentPath(item));
      }
      evt.refreshTree();
      evt.showSuccessMessage(t("unreferenced.removeSuccess"));
      load();
    }).catch((err) => showError(err));
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, margin: '20px 24px', flex: 1 }}>

        <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
          <Tooltip title={t("unreferenced.reload")}>
            <span>
              <IconButton size="small" onClick={load} disabled={items === null} aria-label="reload"
                sx={{ color: 'var(--text-muted)' }}>
                <RefreshIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        </Box>

        {items === null ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', mt: 2 }}>
            <CircularProgress size={24} />
          </Box>
        ) : items.length === 0 ? (
          <Typography variant="body2" sx={{ color: 'var(--text-muted)', mt: 1, fontSize: '13px', textAlign: 'left' }}>
            {t("unreferenced.empty")}
          </Typography>
        ) : (
          <List dense disablePadding>
            {items.map((item) => (
              <ListItemButton
                key={item.id}
                onClick={() => handleOpen(item)}
                sx={{
                  py: 0.5,
                  textAlign: 'left',
                  '&:hover': { backgroundColor: 'var(--bg-elevated)' },
                }}
              >
                <Typography component="span" sx={{
                  fontSize: '11px', color: 'var(--text-muted)', width: 90, flexShrink: 0,
                }}>
                  {t("unreferenced." + item.type)}
                </Typography>
                <ListItemText
                  primary={<>
                    {item.name || item.id}
                    {item.private && <LockIcon sx={{ fontSize: '12px', ml: 0.5, verticalAlign: 'middle', color: 'var(--text-muted)' }} />}
                  </>}
                  secondary={item.parentName}
                  primaryTypographyProps={{ fontSize: '13px', textAlign: 'left' }}
                  secondaryTypographyProps={{ fontSize: '11px', textAlign: 'left', color: 'var(--text-muted)' }}
                />
                {!readOnly && <ListItemIcon sx={{ minWidth: 'auto' }}>
                  <Tooltip title={item.hasLayers ? t("unreferenced.hasLayers") : t("common.delete")}>
                    <span>
                      <IconButton
                        size="small"
                        aria-label="delete"
                        disabled={item.hasLayers}
                        onClick={(e) => { e.stopPropagation(); setDeleteTarget(item); }}
                        sx={{ '& svg': { fill: item.hasLayers ? 'var(--text-muted)' : 'var(--accent-red)' } }}
                      >
                        <DeleteIcon fontSize="small" />
                      </IconButton>
                    </span>
                  </Tooltip>
                </ListItemIcon>}
              </ListItemButton>
            ))}
          </List>
        )}
      </Box>

      {/** 削除確認ダイアログ */}
      <Dialog
        open={!!deleteTarget}
        onClose={() => setDeleteTarget(null)}
        PaperProps={{ style: { backgroundColor: 'var(--bg-button)' } }}
      >
        <DialogTitle style={{ color: 'var(--text-secondary)' }}>{t("unreferenced.deleteTitle")}</DialogTitle>
        <DialogContent>
          <DialogContentText style={{ color: 'var(--text-secondary)' }}>
            {t("unreferenced.deleteConfirm", { name: deleteTarget?.name || deleteTarget?.id || "" })}
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <ActionButton variant="cancel" label={t("common.cancel")} icon={<CloseIcon />} onClick={() => setDeleteTarget(null)} />
          <ActionButton variant="delete" label={t("common.delete")} icon={<DeleteIcon />} onClick={handleDeleteConfirm} />
        </DialogActions>
      </Dialog>
    </Box>
  );
}

export default UnreferencedSetting;
