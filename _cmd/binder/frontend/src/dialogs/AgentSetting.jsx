import { useEffect, useRef, useState, useContext } from "react";
import { Browser, Events } from '@wailsio/runtime';

import { Box, FormControl, FormLabel, IconButton, InputAdornment, List, ListItem, ListItemButton, ListItemText, TextField, Tooltip } from "@mui/material";
import FolderOpenIcon from '@mui/icons-material/FolderOpen';
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined';
import HelpOutlineIcon from '@mui/icons-material/HelpOutline';
import CheckIcon from '@mui/icons-material/Check';
import AddIcon from '@mui/icons-material/Add';
import DeleteIcon from '@mui/icons-material/Delete';
import StarIcon from '@mui/icons-material/Star';
import StarBorderIcon from '@mui/icons-material/StarBorder';

import { GetAgents, SaveAgents } from "../../bindings/binder/api/app";
import { SelectFile } from "../../bindings/main/window";
import { EventContext } from "../Event";
import { useDialogMessage } from './components/DialogError';
import { ActionButton } from './components/ActionButton';
import { MANUAL_AI_URL } from '../manual';
import { agentLabel, defaultAgentIndex } from '../agentName';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * Binder から頼むときに起動する外のエージェントの CLI の設定（_docs/ai-editing.md の「Binder から頼む」）。
 * 幾つでも足せ、どれを使うかはバインダーごとに会話のウィンドウで選ぶ（選んでいないバインダーは既定のもの。星で選ぶ）。
 * バインダーで使うもののプログラムが空なら、左メニューに頼むボタンを出さない。
 * binder-mcp のパスは持たない（${mcpConfig} はアプリの中の MCP につなぐ。_docs/ai-editing.md の「アプリの中の MCP」）。
 */
function AgentSetting() {

  const evt = useContext(EventContext);
  const { showError } = useDialogMessage();
  const { t } = useTranslation();

  // 編集中の一覧。足したもの（ID がまだ無い）も選べるように、画面の中だけの key を持たせる
  const [agents, setAgents] = useState([]);
  const [selected, setSelected] = useState(-1);
  const keyRef = useRef(0);

  const withKeys = (list) => (list || []).map((a) => ({
    id: a.id || "",
    name: a.name || "",
    default: !!a.default,
    program: a.program || "",
    args: a.args || "",
    continueArgs: a.continueArgs || "",
    key: ++keyRef.current,
  }));

  useEffect(() => {
    GetAgents().then((list) => {
      const next = withKeys(list);
      setAgents(next);
      setSelected(next.length > 0 ? 0 : -1);
    }).catch((err) => showError(err));
  }, []);

  const current = selected >= 0 ? agents[selected] : null;
  const defIndex = defaultAgentIndex(agents);

  const update = (field, value) => {
    setAgents((prev) => prev.map((a, i) => (i === selected ? { ...a, [field]: value } : a)));
  };

  const handleAdd = () => {
    const next = [...agents, { id: "", name: "", default: false, program: "", args: "", continueArgs: "", key: ++keyRef.current }];
    setAgents(next);
    setSelected(next.length - 1);
  };

  const handleRemove = (index) => {
    const next = agents.filter((_, i) => i !== index);
    setAgents(next);
    if (next.length === 0) setSelected(-1);
    else if (selected >= next.length) setSelected(next.length - 1);
    else if (index < selected) setSelected(selected - 1);
  };

  const handleDefault = (index) => {
    setAgents((prev) => prev.map((a, i) => ({ ...a, default: i === index })));
  };

  const selectFile = () => {
    SelectFile("Executable Files", "*.exe;*").then((path) => {
      if (path) update("program", path);
    }).catch((err) => showError(err));
  };

  const handleSave = () => {
    const list = agents.map((a) => ({
      id: a.id,
      name: a.name.trim(),
      default: a.default,
      program: a.program.trim(),
      args: a.args,
      continueArgs: a.continueArgs,
    }));
    const sel = selected;
    SaveAgents(list).then(() => GetAgents()).then((saved) => {
      // 足したものに付いた ID を受け取り直す
      const next = withKeys(saved);
      setAgents(next);
      setSelected(next.length === 0 ? -1 : Math.min(sel, next.length - 1));
      evt.showSuccessMessage(t("common.updated"));
      // 左メニューの頼むボタンとバインダー設定の選択を出し直す
      Events.Emit('binder:agent:changed');
    }).catch((err) => showError(err));
  };

  // 欄の名前と、何を書く欄かのバルーン
  const label = (text, hint) => (
    <FormLabel sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
      {text}
      <Tooltip title={<span style={{ whiteSpace: 'pre-line' }}>{hint}</span>} placement="right">
        <InfoOutlinedIcon sx={{ fontSize: '16px', color: 'var(--text-muted)' }} />
      </Tooltip>
    </FormLabel>
  );

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      <Box sx={{ display: 'flex', flex: 1, minHeight: 0 }}>

        {/** 一覧（星で既定を選ぶ） */}
        <Box sx={{
          width: 180,
          flexShrink: 0,
          borderRight: '1px solid var(--border-primary)',
          backgroundColor: 'var(--bg-overlay)',
          display: 'flex',
          flexDirection: 'column',
        }}>
          <Box sx={{ px: 1, py: 0.8, borderBottom: '1px solid var(--border-primary)', flexShrink: 0, display: 'flex', justifyContent: 'flex-end' }}>
            <ActionButton variant="save" label={t("common.add")} icon={<AddIcon />} onClick={handleAdd} size="small" />
          </Box>
          <Box sx={{ flex: 1, overflowY: 'auto' }}>
            <List disablePadding data-testid="agent-list">
              {agents.map((a, i) => (
                <ListItem key={a.key} disablePadding
                  secondaryAction={
                    <IconButton size="small" aria-label={t("common.delete")}
                      onClick={(e) => { e.stopPropagation(); handleRemove(i); }}
                      sx={{ '& svg': { fill: 'var(--accent-red)' }, mr: -1 }}>
                      <DeleteIcon sx={{ fontSize: '15px' }} />
                    </IconButton>
                  }>
                  <Tooltip title={i === defIndex ? t("setting.agentDefault") : t("setting.agentMakeDefault")}>
                    <IconButton size="small" aria-label={i === defIndex ? "default" : "make-default"}
                      onClick={() => handleDefault(i)}
                      sx={{ p: '2px', ml: 0.5, color: i === defIndex ? 'var(--accent-primary)' : 'var(--text-muted)' }}>
                      {i === defIndex ? <StarIcon sx={{ fontSize: '16px' }} /> : <StarBorderIcon sx={{ fontSize: '16px' }} />}
                    </IconButton>
                  </Tooltip>
                  <ListItemButton selected={i === selected} onClick={() => setSelected(i)}
                    sx={{
                      py: 0.6, pl: 0.5, pr: 4,
                      '&.Mui-selected': { backgroundColor: 'var(--selected-menu)', color: 'var(--selected-text)' },
                      '&.Mui-selected:hover': { backgroundColor: 'var(--selected-menu)' },
                      '&:hover': { backgroundColor: 'var(--bg-elevated)' },
                    }}>
                    <ListItemText primary={agentLabel(a, t)}
                      primaryTypographyProps={{ fontSize: '13px', noWrap: true }} />
                  </ListItemButton>
                </ListItem>
              ))}
            </List>
          </Box>
        </Box>

        {/** 選んでいるものの設定 */}
        <div className="formGrid" style={{ padding: '20px 24px', flex: 1, minWidth: 0, minHeight: 0, overflowY: 'auto' }}>
          <div className="formContainer">

            {/** マニュアルを開く */}
            <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
              <Tooltip title={t("setting.agentManual")}>
                <IconButton size="small" aria-label="manual" onClick={() => Promise.resolve(Browser.OpenURL(MANUAL_AI_URL)).catch((err) => showError(err))}>
                  <HelpOutlineIcon fontSize="small" />
                </IconButton>
              </Tooltip>
            </Box>

            {current && (<>
              {/** 会話のウィンドウで選ぶときの名前 */}
              <FormControl>
                {label(t("setting.agentName"), t("setting.agentNameHint"))}
                <TextField size="small" value={current.name} onChange={(e) => update("name", e.target.value)} />
              </FormControl>

              {/** 起動する CLI */}
              <FormControl>
                {label(t("setting.agentProgram"), t("setting.agentProgramHint"))}
                <TextField size="small" value={current.program} onChange={(e) => update("program", e.target.value)}
                  InputProps={{
                    endAdornment: (
                      <InputAdornment position="end">
                        <IconButton size="small" aria-label={t("setting.agentProgram")} onClick={selectFile}>
                          <FolderOpenIcon fontSize="small" />
                        </IconButton>
                      </InputAdornment>
                    ),
                  }} />
              </FormControl>

              {/** 引数。置き換える印はバルーンで見せる */}
              <FormControl>
                {label(t("setting.agentArgs"), t("setting.agentArgsHint") + "\n\n" + t("setting.agentArgsMarks"))}
                <TextField size="small" multiline minRows={2} value={current.args} onChange={(e) => update("args", e.target.value)} />
              </FormControl>

              {/** 同じ会話の 2 通目からの引数。空なら毎回上の引数で起動する */}
              <FormControl>
                {label(t("setting.agentContinueArgs"), t("setting.agentContinueArgsHint"))}
                <TextField size="small" multiline minRows={2} value={current.continueArgs} onChange={(e) => update("continueArgs", e.target.value)} />
              </FormControl>
            </>)}

          </div>
        </div>
      </Box>

      {/** 保存（下部に固定）。一覧ごと保存する */}
      <Box sx={{
        display: 'flex',
        justifyContent: 'flex-end',
        p: 2,
        flexShrink: 0,
        borderTop: '1px solid var(--border-primary)',
        backgroundColor: 'var(--bg-dialog)',
      }}>
        <ActionButton variant="save" label={t("common.save")} icon={<CheckIcon style={{ filter: 'drop-shadow(2px 2px 2px currentColor)' }} />} onClick={handleSave} />
      </Box>
    </Box>
  );
}

export default AgentSetting;
