import { useContext, useEffect, useRef, useState } from 'react';
import { Box, CircularProgress, TextField, Typography } from '@mui/material';
import SendIcon from '@mui/icons-material/Send';
import StopIcon from '@mui/icons-material/Stop';

import { AutoSave, RunAgent, StopAgent } from '../../bindings/binder/api/app';
import { flushSave } from '../components/editor/editor-save';
import { EventContext } from '../Event';
import ModalWrapper from './components/ModalWrapper';
import { useDialogMessage } from './components/DialogError';
import { ActionButton } from './components/ActionButton';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * Binder から頼む（_docs/ai-editing.md の「Binder から頼む」）。
 *
 * 頼むと、待っている保存を済ませて未記録の変更を記録し、バインダーを読み取り専用で開き直してロックを外す（onHandOver）。
 * 設定のコマンド（外のエージェントの CLI）を起動して終わるまで待ち、書ける形で開き直す（onReopen）。
 * 開き直したときに、外部の記録の知らせ（TakeDoctorReport）で CLI がした記録が出る。
 *
 * @param {{ open: boolean, onClose: () => void, target: { mode: string, id: string, selection: string } | null,
 *           onHandOver: () => Promise<boolean>, onReopen: () => Promise<boolean> }} props
 */
function AgentModal({ open, onClose, target, onHandOver, onReopen }) {
  const { t } = useTranslation();
  const [running, setRunning] = useState(false);
  return (
    <ModalWrapper open={open} onClose={() => { if (!running) onClose(); }} closable={!running}
      title={t("agent.title")} width="800px" height="70vh">
      <AgentPanel open={open} target={target} onHandOver={onHandOver} onReopen={onReopen} onRunningChange={setRunning} />
    </ModalWrapper>
  );
}

/** 経過時間を m:ss にする */
export function formatElapsed(sec) {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

function AgentPanel({ open, target, onHandOver, onReopen, onRunningChange }) {
  const { t } = useTranslation();
  const evt = useContext(EventContext);
  const { showError } = useDialogMessage();

  const [prompt, setPrompt] = useState("");
  const [running, setRunning] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [result, setResult] = useState(null);
  const timerRef = useRef(null);

  // 開き直したら前の返事を消す（頼んだ文は残す）
  useEffect(() => {
    if (open) setResult(null);
  }, [open]);

  useEffect(() => () => clearInterval(timerRef.current), []);

  const changeRunning = (v) => {
    setRunning(v);
    onRunningChange?.(v);
    clearInterval(timerRef.current);
    if (v) {
      const start = Date.now();
      setElapsed(0);
      timerRef.current = setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 1000);
    }
  };

  const handleRun = async () => {
    const text = prompt.trim();
    if (!text || running) return;
    setResult(null);
    setStopping(false);
    changeRunning(true);
    let handedOver = false;
    try {
      // 1. 入力のあと保存を待っている本文を保存し、未記録の変更を記録する（エージェントの記録に混ぜない）
      await flushSave();
      const n = await AutoSave();
      if (n > 0) evt.commitDone();

      // 2. 読み取り専用で開き直してロックを外す（binder-mcp が書けるように）
      handedOver = await onHandOver();
      if (!handedOver) return;

      // 3. 起動して終わるまで待つ
      const res = await RunAgent(text, target?.mode ?? "", target?.id ?? "", target?.selection ?? "");
      setResult(res);
    } catch (err) {
      showError(err);
    } finally {
      // 4. 書ける形で開き直す（止めたときも）。外部の記録の知らせが出る
      if (handedOver) {
        await onReopen();
      }
      changeRunning(false);
    }
  };

  const handleStop = () => {
    setStopping(true);
    StopAgent().catch((err) => showError(err));
  };

  // 返事: 止めた・失敗した（終了コードが 0 でない）・出力
  let status = null;
  let body = "";
  if (result) {
    if (result.stopped) {
      status = t("agent.stopped");
    } else if (result.exitCode !== 0) {
      status = t("agent.failed", { code: result.exitCode });
    }
    body = result.output || "";
    if ((result.stopped || result.exitCode !== 0) && result.errorOutput) {
      body = body ? body + "\n\n" + result.errorOutput : result.errorOutput;
    }
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0, p: 2, gap: 2 }}>
      <TextField
        multiline
        minRows={4}
        maxRows={10}
        value={prompt}
        disabled={running}
        onChange={(e) => setPrompt(e.target.value)}
        onKeyDown={(e) => {
          // Ctrl+Enter で頼む
          if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
            e.preventDefault();
            handleRun();
          }
        }}
        inputProps={{ 'aria-label': t("agent.prompt") }}
        sx={{ flexShrink: 0 }}
      />

      <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, flexShrink: 0 }}>
        {running ? (
          <>
            <CircularProgress size={20} />
            <Typography variant="body2" aria-label="elapsed">{t("agent.running", { time: formatElapsed(elapsed) })}</Typography>
            <Box sx={{ flex: 1 }} />
            <ActionButton variant="delete" label={t("agent.stop")} icon={<StopIcon />} onClick={handleStop} disabled={stopping} />
          </>
        ) : (
          <>
            <Box sx={{ flex: 1 }} />
            <ActionButton variant="confirm" label={t("agent.run")} icon={<SendIcon />} onClick={handleRun} disabled={!prompt.trim()} />
          </>
        )}
      </Box>

      {result && (
        <Box sx={{ flex: 1, minHeight: 0, overflowY: 'auto', borderTop: '1px solid var(--border-primary)', pt: 2 }}>
          {status && (
            <Typography variant="body2" sx={{ color: 'var(--accent-red)', mb: 1 }}>{status}</Typography>
          )}
          <Typography component="div" variant="body2" data-testid="agent-output"
            sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', userSelect: 'text' }}>
            {body}
          </Typography>
        </Box>
      )}
    </Box>
  );
}

export default AgentModal;
