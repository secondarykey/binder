import { useEffect, useRef, useState } from 'react';

import { Box, CircularProgress, IconButton, TextField, Toolbar, Tooltip, Typography } from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import SendIcon from '@mui/icons-material/Send';
import StopIcon from '@mui/icons-material/Stop';
import LogoutIcon from '@mui/icons-material/Logout';
import PushPinIcon from '@mui/icons-material/PushPin';
import PushPinOutlinedIcon from '@mui/icons-material/PushPinOutlined';

import { Events, Window } from '@wailsio/runtime';
import { RunAgent, StopAgent } from '../../bindings/binder/api/app';
import { request, AgentHandover, AgentReload, AgentEnd } from '../agentBridge';
import { parseError } from '../error';

import '../assets/App.css';
import '../language';
import { useTranslation } from 'react-i18next';

/** 経過時間を m:ss にする */
export function formatElapsed(sec) {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

/**
 * Binder から頼む会話のウィンドウ（_docs/ai-editing.md の「Binder から頼む」）。
 *
 * 送ると、メインウィンドウにバインダーを読み取り専用で開き直してもらい（1 通目だけ。ロックを外す）、
 * 設定のコマンド（外のエージェントの CLI）を起動して返事を待つ。2 通目からは続けるときの引数で起動する。
 * 返事が来たら、メインウィンドウは読み取り専用のまま読み直す（エージェントの変更が見える）。
 * 「会話を終える」かウィンドウを閉じると、メインウィンドウは書ける形で開き直し、記録を知らせる。
 * やり取りは画面に並べるだけで、中身は CLI が覚えている（閉じたら消える）。
 */
function AgentApp() {
  const { t } = useTranslation();

  // { role: 'user' | 'agent', text, status? }
  const [messages, setMessages] = useState([]);
  const [prompt, setPrompt] = useState("");
  const [running, setRunning] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [pin, setPin] = useState(false);
  // 会話の 2 通目からか（続けるときの引数で起動する）
  const startedRef = useRef(false);
  const timerRef = useRef(null);
  const listRef = useRef(null);

  useEffect(() => () => clearInterval(timerRef.current), []);

  // 新しいやり取りが来たら下まで送る
  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [messages, running]);

  const push = (m) => setMessages((prev) => [...prev, m]);

  const changeRunning = (v) => {
    setRunning(v);
    clearInterval(timerRef.current);
    if (v) {
      const start = Date.now();
      setElapsed(0);
      timerRef.current = setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 1000);
    }
  };

  const handleSend = async () => {
    const text = prompt.trim();
    if (!text || running) return;
    push({ role: 'user', text });
    setPrompt("");
    setStopping(false);
    changeRunning(true);
    try {
      // 読み取り専用にしてもらい（済んでいれば何もしない）、メインウィンドウで見ているものを受け取る
      const hand = await request(AgentHandover);
      if (!hand.ok) {
        push({ role: 'agent', text: '', status: t("agent.handoverFailed") });
        return;
      }
      const target = hand.target || {};
      const res = await RunAgent(text, target.mode ?? "", target.id ?? "", target.selection ?? "", startedRef.current);
      startedRef.current = true;

      let status;
      if (res.stopped) status = t("agent.stopped");
      else if (res.exitCode !== 0) status = t("agent.failed", { code: res.exitCode });
      let body = res.output || "";
      if ((res.stopped || res.exitCode !== 0) && res.errorOutput) {
        body = body ? body + "\n\n" + res.errorOutput : res.errorOutput;
      }
      push({ role: 'agent', text: body, status });

      // エージェントの変更をメインウィンドウに出す
      Events.Emit(AgentReload);
    } catch (err) {
      push({ role: 'agent', text: '', status: parseError(err).body || String(err) });
    } finally {
      changeRunning(false);
    }
  };

  const handleStop = () => {
    setStopping(true);
    StopAgent().catch(() => {});
  };

  // 会話を終える: 書ける形で開き直してもらい、やり取りを消す（次は新しい会話）
  const handleEnd = () => {
    Events.Emit(AgentEnd);
    startedRef.current = false;
    setMessages([]);
  };

  const handlePin = () => {
    const p = !pin;
    setPin(p);
    Window.SetAlwaysOnTop(p);
  };

  return (
    <div id="AgentApp" style={{ display: 'flex', flexDirection: 'column', height: '100vh', backgroundColor: 'var(--bg-app)', color: 'var(--text-primary)' }}>
      <Toolbar className="binderTitle" variant="dense" onDoubleClick={() => Window.ToggleMaximise()}>
        <Typography variant="body2" noWrap>{t("agent.title")}</Typography>
        <div style={{ flex: 1 }} />
        <Tooltip title={t("agent.end")}>
          <span>
            <IconButton size="small" color="inherit" aria-label="end" onClick={handleEnd}
              disabled={running || messages.length === 0} sx={{ '--wails-draggable': 'no-drag' }}>
              <LogoutIcon fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
        <IconButton id="pinBtn" className={pin ? "top" : ""} size="small" color="inherit" aria-label="pin" onClick={handlePin}>
          {pin
            ? <PushPinIcon fontSize="small" />
            : <PushPinOutlinedIcon fontSize="small" sx={{ transform: 'rotate(45deg)' }} />
          }
        </IconButton>
        <IconButton size="small" color="inherit" aria-label="close" sx={{ mr: 1 }} onClick={() => Window.Close()}>
          <CloseIcon fontSize="small" />
        </IconButton>
      </Toolbar>

      {/** やり取り */}
      <Box ref={listRef} data-testid="agent-messages"
        sx={{ flex: 1, minHeight: 0, overflowY: 'auto', p: 2, display: 'flex', flexDirection: 'column', gap: 1.5 }}>
        {messages.map((m, i) => (
          <Box key={i} data-role={m.role}
            sx={{
              alignSelf: m.role === 'user' ? 'flex-end' : 'flex-start',
              maxWidth: '85%',
              px: 1.5, py: 1,
              borderRadius: '8px',
              backgroundColor: m.role === 'user' ? 'var(--bg-button)' : 'var(--bg-surface)',
              border: '1px solid var(--border-subtle)',
            }}>
            {m.status && (
              <Typography variant="body2" sx={{ color: 'var(--accent-red)', mb: m.text ? 0.5 : 0 }}>{m.status}</Typography>
            )}
            {m.text && (
              <Typography component="div" variant="body2"
                sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', userSelect: 'text' }}>
                {m.text}
              </Typography>
            )}
          </Box>
        ))}
        {running && (
          <Box sx={{ alignSelf: 'flex-start', display: 'flex', alignItems: 'center', gap: 1 }}>
            <CircularProgress size={16} />
            <Typography variant="body2" sx={{ color: 'var(--text-muted)' }}>{t("agent.running", { time: formatElapsed(elapsed) })}</Typography>
          </Box>
        )}
      </Box>

      {/** 入力 */}
      <Box sx={{ display: 'flex', alignItems: 'flex-end', gap: 1, p: 1.5, borderTop: '1px solid var(--border-primary)', flexShrink: 0 }}>
        <TextField
          multiline
          minRows={2}
          maxRows={8}
          fullWidth
          size="small"
          value={prompt}
          disabled={running}
          onChange={(e) => setPrompt(e.target.value)}
          onKeyDown={(e) => {
            // Ctrl+Enter で送る
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
              e.preventDefault();
              handleSend();
            }
          }}
          inputProps={{ 'aria-label': t("agent.prompt") }}
        />
        {running ? (
          <Tooltip title={t("agent.stop")}>
            <span>
              <IconButton aria-label="stop" onClick={handleStop} disabled={stopping}>
                <StopIcon sx={{ color: stopping ? undefined : 'var(--accent-red)' }} />
              </IconButton>
            </span>
          </Tooltip>
        ) : (
          <Tooltip title={t("agent.run")}>
            <span>
              <IconButton aria-label="send" onClick={handleSend} disabled={!prompt.trim()}>
                <SendIcon sx={{ color: prompt.trim() ? 'var(--accent-blue)' : undefined }} />
              </IconButton>
            </span>
          </Tooltip>
        )}
      </Box>
    </div>
  );
}

export default AgentApp;
