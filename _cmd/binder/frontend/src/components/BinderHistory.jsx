import { useEffect, useState, useContext } from "react";

import { GetHistories } from "../../bindings/binder/api/app";
import { OpenOverallHistoryWindow } from "../../bindings/main/window";
import { List, ListItemButton, ListItemText, IconButton, Tooltip, CircularProgress } from "@mui/material";
import HistoryIcon from '@mui/icons-material/History';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';

import {EventContext} from '../Event';
import { copyClipboard } from '../clipboard';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * 履歴からバインダーの選択を行う
 * @param {{ openingDir?: string }} props openingDir は開いている途中のバインダー。その行に印を出す
 * @returns
 */
function BinderHistory(props) {

  const evt = useContext(EventContext)
  const { t } = useTranslation();
  const [histories, setHistories] = useState([]);

  useEffect(() => {
    GetHistories().then((s) => {
      setHistories(s);
    });
  }, [])

  //保存
  const handleSelect = (val) => {
    evt.openBinder(val);
  }

  //パスをクリップボードにコピーする
  const handleCopyPath = (val) => {
    copyClipboard(val)
      .then(() => evt.showSuccessMessage(t('binderHistory.copied')))
      .catch((err) => evt.showErrorMessage(err));
  }

  return (<>
    <h3 style={{ margin: "10px", color: "var(--text-primary)" }}>History</h3>
    <List key="historyList">
      {histories.map((p) => {
        const opening = p === props.openingDir;
        return (
          <ListItemButton key={p} onClick={() => handleSelect(p)} selected={opening} aria-busy={opening}
            sx={{
              '&.Mui-selected': { backgroundColor: 'var(--selected-bg)' },
              '&.Mui-selected:hover': { backgroundColor: 'var(--selected-bg)' },
            }}>
            <ListItemText style={{ color: "var(--text-primary)" }} primary={p} />
            {opening && <CircularProgress size={16} sx={{ color: 'var(--text-muted)', mr: 1 }} />}
            <Tooltip title={t('binderHistory.copyPath')} placement="left">
              <IconButton
                size="small"
                onClick={(e) => { e.stopPropagation(); handleCopyPath(p); }}
                sx={{ color: 'var(--text-muted)', '&:hover': { color: 'var(--text-primary)' } }}
              >
                <ContentCopyIcon fontSize="small" />
              </IconButton>
            </Tooltip>
            <Tooltip title={t('binderHistory.history')} placement="left">
              <IconButton
                size="small"
                onClick={(e) => { e.stopPropagation(); OpenOverallHistoryWindow(p); }}
                sx={{ color: 'var(--text-muted)', '&:hover': { color: 'var(--text-primary)' } }}
              >
                <HistoryIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          </ListItemButton>
        )
      })}
    </List>

  </>);
}
export default BinderHistory;
