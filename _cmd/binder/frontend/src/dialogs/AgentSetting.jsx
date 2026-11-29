import { useEffect, useState, useContext } from "react";
import { Browser, Events } from '@wailsio/runtime';

import { Box, FormControl, FormLabel, IconButton, InputAdornment, TextField, Tooltip } from "@mui/material";
import FolderOpenIcon from '@mui/icons-material/FolderOpen';
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined';
import HelpOutlineIcon from '@mui/icons-material/HelpOutline';
import CheckIcon from '@mui/icons-material/Check';

import { GetAgent, SaveAgent } from "../../bindings/binder/api/app";
import { SelectFile } from "../../bindings/main/window";
import { EventContext } from "../Event";
import { useDialogMessage } from './components/DialogError';
import { ActionButton } from './components/ActionButton';
import { MANUAL_AI_URL } from '../manual';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * Binder から頼むときに起動する外のエージェントの CLI の設定（_docs/ai-editing.md の「Binder から頼む」）。
 * プログラムが空なら、左メニューに頼むボタンを出さない。
 */
function AgentSetting() {

  const evt = useContext(EventContext);
  const { showError } = useDialogMessage();
  const { t } = useTranslation();

  const [program, setProgram] = useState("");
  const [args, setArgs] = useState("");
  const [continueArgs, setContinueArgs] = useState("");
  const [mcpPath, setMcpPath] = useState("");

  useEffect(() => {
    GetAgent().then((a) => {
      if (a) {
        setProgram(a.program || "");
        setArgs(a.args || "");
        setContinueArgs(a.continueArgs || "");
        setMcpPath(a.mcpPath || "");
      }
    }).catch((err) => showError(err));
  }, []);

  const selectFile = (setter) => {
    SelectFile("Executable Files", "*.exe;*").then((path) => {
      if (path) setter(path);
    }).catch((err) => showError(err));
  };

  const handleSave = () => {
    SaveAgent({ program: program.trim(), args: args, continueArgs: continueArgs, mcpPath: mcpPath.trim() }).then(() => {
      evt.showSuccessMessage(t("common.updated"));
      // 左メニューの頼むボタンを出し直す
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

  const fileAdornment = (setter, label) => (
    <InputAdornment position="end">
      <IconButton size="small" aria-label={label} onClick={() => selectFile(setter)}>
        <FolderOpenIcon fontSize="small" />
      </IconButton>
    </InputAdornment>
  );

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
      <div className="formGrid" style={{ padding: '20px 24px', flex: 1, minHeight: 0, overflowY: 'auto' }}>
        <div className="formContainer">

          {/** マニュアルを開く */}
          <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Tooltip title={t("setting.agentManual")}>
              <IconButton size="small" aria-label="manual" onClick={() => Promise.resolve(Browser.OpenURL(MANUAL_AI_URL)).catch((err) => showError(err))}>
                <HelpOutlineIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          </Box>

          {/** 起動する CLI */}
          <FormControl>
            {label(t("setting.agentProgram"), t("setting.agentProgramHint"))}
            <TextField size="small" value={program} onChange={(e) => setProgram(e.target.value)}
              InputProps={{ endAdornment: fileAdornment(setProgram, t("setting.agentProgram")) }} />
          </FormControl>

          {/** 引数。置き換える印はバルーンで見せる */}
          <FormControl>
            {label(t("setting.agentArgs"), t("setting.agentArgsHint") + "\n\n" + t("setting.agentArgsMarks"))}
            <TextField size="small" multiline minRows={2} value={args} onChange={(e) => setArgs(e.target.value)} />
          </FormControl>

          {/** 同じ会話の 2 通目からの引数。空なら毎回上の引数で起動する */}
          <FormControl>
            {label(t("setting.agentContinueArgs"), t("setting.agentContinueArgsHint"))}
            <TextField size="small" multiline minRows={2} value={continueArgs} onChange={(e) => setContinueArgs(e.target.value)} />
          </FormControl>

          {/** binder-mcp。${mcpConfig} の設定の JSON に書く */}
          <FormControl>
            {label(t("setting.agentMcpPath"), t("setting.agentMcpPathHint"))}
            <TextField size="small" value={mcpPath} onChange={(e) => setMcpPath(e.target.value)}
              InputProps={{ endAdornment: fileAdornment(setMcpPath, t("setting.agentMcpPath")) }} />
          </FormControl>

        </div>
      </div>

      {/** 保存（下部に固定） */}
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
