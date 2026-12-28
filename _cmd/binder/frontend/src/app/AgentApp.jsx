import { useEffect, useRef, useState } from 'react';

import { Box, Button, Chip, CircularProgress, IconButton, MenuItem, Popover, Select, TextField, Toolbar, Tooltip, Typography } from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import KeyboardReturnIcon from '@mui/icons-material/KeyboardReturn';
import StopIcon from '@mui/icons-material/Stop';
import AddCommentOutlinedIcon from '@mui/icons-material/AddCommentOutlined';
import FolderOutlinedIcon from '@mui/icons-material/FolderOutlined';
import SnippetFolderOutlinedIcon from '@mui/icons-material/SnippetFolderOutlined';
import CreateNewFolderOutlinedIcon from '@mui/icons-material/CreateNewFolderOutlined';
import PushPinIcon from '@mui/icons-material/PushPin';
import PushPinOutlinedIcon from '@mui/icons-material/PushPinOutlined';
import AutoAwesomeIcon from '@mui/icons-material/AutoAwesome';
import AttachFileIcon from '@mui/icons-material/AttachFile';
import InsertDriveFileOutlinedIcon from '@mui/icons-material/InsertDriveFileOutlined';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import CheckIcon from '@mui/icons-material/Check';

import { Browser, Events, Window } from '@wailsio/runtime';
import {
  RunAgent, StopAgent, GetAgentDirs, SaveAgentDirs, GetAgents, GetBinderAgentID, SaveBinderAgentID,
  GetAgentConversation, EndAgentConversation, AttachAgentFiles, AttachAgentData, RemoveAgentFile,
} from '../../bindings/binder/api/app';
import { SelectFolder, SelectFiles } from '../../bindings/main/window';
import { request, AgentHandover, AgentReload, AgentEnd } from '../agentBridge';
import { parseError } from '../error';
import { loadMarked, createMarkdown, agentCodeText } from '../agentMarkdown';
import { agentLabel, defaultAgentIndex } from '../agentName';
import { copyClipboard } from '../clipboard';

import '../assets/App.css';
import '../assets/AgentApp.css';
import '../language';
import { useTranslation } from 'react-i18next';

/** フォルダのパスから、札に出す名前（最後のフォルダ名）を返す。ドライブの直下なら D: のように */
export function dirLabel(path) {
  const parts = String(path ?? '').split(/[\\/]+/).filter(Boolean);
  return parts.length > 0 ? parts[parts.length - 1] : String(path ?? '');
}

/** 経過時間を m:ss にする */
export function formatElapsed(sec) {
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

/**
 * CLI の結果を画面のやり取りにする。止めた・失敗したときは標準エラーも並べる。
 * r は RunAgent の結果（output）か、記録のやり取り（text）
 */
export function agentMessage(r, t) {
  let status;
  if (r.stopped) status = t("agent.stopped");
  else if (r.exitCode) status = t("agent.failed", { code: r.exitCode });
  let text = (r.output ?? r.text) || "";
  if ((r.stopped || r.exitCode) && r.errorOutput) {
    text = text ? text + "\n\n" + r.errorOutput : r.errorOutput;
  }
  return { role: 'agent', text, status };
}

/**
 * 記録の時刻（Go の time.Time の JSON）をミリ秒にする。無い・読めない・ゼロ値（0001 年）なら null
 */
export function parseTime(v) {
  if (!v) return null;
  const ms = Date.parse(v);
  if (Number.isNaN(ms) || new Date(ms).getFullYear() < 1970) return null;
  return ms;
}

/** やり取りに時刻（ミリ秒）を足す。時刻が無ければそのまま */
function withTime(m, ms) {
  return ms != null ? { ...m, time: ms } : m;
}

/** やり取りの記録（GetAgentConversation）を画面のやり取りにする */
export function conversationMessages(conv, t) {
  return (conv?.messages || []).map((m) => withTime(
    m.role === 'agent' ? agentMessage(m, t) : userMessage(m.text, (m.files || []).map((p) => ({ path: p, name: dirLabel(p) }))),
    parseTime(m.time)));
}

/** 自分の言葉。添付したファイル（{ path, name }）があれば持たせる */
function userMessage(text, files) {
  const m = { role: 'user', text: text || "" };
  return files?.length > 0 ? { ...m, files } : m;
}

/** 添付のバイト数を 12 KB のように出す */
export function formatSize(n) {
  if (!(n >= 0)) return "";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

const PASTE_EXT = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp', 'image/bmp': 'bmp' };

/**
 * 貼り付けたファイル（クリップボードの画像は名前が image.png に決まっている）に付ける名前。
 * 貼り付けた画像は pasted-20261214-153012.png のように時刻で分ける。名前のあるファイルはそのまま
 */
export function pastedName(file, now = new Date()) {
  const name = file?.name || "";
  if (name && name !== 'image.png') return name;
  const d = now;
  const stamp = `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}-${pad2(d.getHours())}${pad2(d.getMinutes())}${pad2(d.getSeconds())}`;
  return `pasted-${stamp}.${PASTE_EXT[file?.type] || 'png'}`;
}

/** File の中身を Base64 で読む（AttachAgentData に渡す） */
function readBase64(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).replace(/^data:[^,]*,/, ''));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(file);
  });
}

// コピーしたあと、印（チェック）を出しておく時間
const COPIED_MS = 1500;

/**
 * 発言をコピーするボタン。返事は描いた見た目ではなく、元の Markdown のまま写す。
 * ふだんは薄く、発言にカーソルを当てると見せる（CSS の .agentCopy）
 */
function CopyButton({ text }) {
  const { t } = useTranslation();
  const [state, setState] = useState("");
  const timerRef = useRef(null);
  useEffect(() => () => clearTimeout(timerRef.current), []);
  const handleCopy = () => {
    copyClipboard(text).then(() => setState("copied")).catch(() => setState("failed")).finally(() => {
      clearTimeout(timerRef.current);
      timerRef.current = setTimeout(() => setState(""), COPIED_MS);
    });
  };
  const title = state === "copied" ? t("agent.copied") : state === "failed" ? t("agent.copyFailed") : t("agent.copy");
  return (
    <Tooltip title={title}>
      <IconButton size="small" aria-label="copy" className={state ? "agentCopy shown" : "agentCopy"} onClick={handleCopy}>
        {state === "copied" ? <CheckIcon sx={{ fontSize: '14px' }} /> : <ContentCopyIcon sx={{ fontSize: '14px' }} />}
      </IconButton>
    </Tooltip>
  );
}

/** 添付したファイルの札。onDelete があれば × で外せる */
function FileChip({ file, onDelete }) {
  const size = formatSize(file.size);
  return (
    <Tooltip title={size ? `${file.name} (${size})` : file.name}>
      <Chip size="small" variant="outlined" label={file.name} aria-label={file.name}
        icon={<InsertDriveFileOutlinedIcon />}
        onDelete={onDelete}
        className="agentFileChip"
        sx={{
          height: '20px', maxWidth: '220px', fontSize: '11px', color: 'var(--text-muted)', borderColor: 'var(--border-subtle)',
          '& .MuiChip-icon': { fontSize: '14px', color: 'var(--text-muted)' },
          '& .MuiChip-deleteIcon': { fontSize: '14px', color: 'var(--text-muted)' },
        }} />
    </Tooltip>
  );
}

const pad2 = (n) => String(n).padStart(2, '0');

/**
 * やり取りの時刻を出す形にする。今日なら 14:32、今年なら 12/3 14:32、それより前なら 2025/12/3 14:32
 */
export function formatTime(ms, now = Date.now()) {
  const d = new Date(ms);
  const n = new Date(now);
  const hm = `${d.getHours()}:${pad2(d.getMinutes())}`;
  if (d.toDateString() === n.toDateString()) return hm;
  const md = `${d.getMonth() + 1}/${d.getDate()}`;
  return d.getFullYear() === n.getFullYear() ? `${md} ${hm}` : `${d.getFullYear()}/${md} ${hm}`;
}

/**
 * 返事の下に出す文。返ってきた時刻と、すぐ前の頼んだ文からかかった時間（どちらも分かるときだけ）
 */
export function replyMeta(reply, prev, now = Date.now()) {
  if (reply?.time == null) return "";
  const time = formatTime(reply.time, now);
  if (prev?.role !== 'user' || prev.time == null || reply.time < prev.time) return time;
  return `${time} · ${formatElapsed(Math.round((reply.time - prev.time) / 1000))}`;
}

// スプリットバーで決める入力欄の高さ（下の余白を含む）の下限と、やり取りとタイトルのために残す高さ
const INPUT_MIN_HEIGHT = 72;
const INPUT_RESERVED = 160;

// Go が会話のウィンドウが前面に戻ったときに送る（IME の状態を戻すため。メインウィンドウの binder:window:focus と同じ）
const AgentFocus = "binder:agent:focus";

/**
 * エージェントの返事。Markdown として描く（marked を読み込むまでと、読み込めなかったときは普通の文）。
 * リンクはこのウィンドウの中で開かず、http(s) だけをブラウザで開く。
 */
function AgentReply({ text, render }) {
  const handleClick = (e) => {
    // コードブロックのコピーのボタン（agentMarkdown.js が置く）。中身だけを写し、しばらくチェックの印にする
    const copy = e.target.closest?.('.agentCodeCopy');
    if (copy) {
      e.preventDefault();
      copyClipboard(agentCodeText(copy)).then(() => {
        copy.classList.add('copied');
        setTimeout(() => copy.classList.remove('copied'), COPIED_MS);
      }).catch(() => {});
      return;
    }
    const a = e.target.closest?.('a');
    if (!a) return;
    e.preventDefault();
    const href = a.getAttribute('href') || '';
    if (/^https?:\/\//i.test(href)) Promise.resolve(Browser.OpenURL(href)).catch(() => {});
  };
  if (!render) {
    return (
      <Typography component="div" variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', userSelect: 'text' }}>
        {text}
      </Typography>
    );
  }
  return <div className="agentMarkdown" onClick={handleClick} dangerouslySetInnerHTML={{ __html: render(text) }} />;
}

/**
 * 返事の頭に置く、話している AI アシスタントの名前。返事を待っている間は印をゆっくり明滅させる
 */
function AgentName({ name, running }) {
  return (
    <div className="agentName">
      <AutoAwesomeIcon className={running ? "agentMark running" : "agentMark"} />
      <span className="agentNameText">{name}</span>
    </div>
  );
}

/**
 * 返事の下に置く段。コピーのボタンと、返ってきた時刻・かかった時間（自分の言葉の吹き出しの下と同じく右寄せで、同じ並び）
 */
function ReplyMeta({ meta, copyText }) {
  if (!meta && !copyText) return null;
  return (
    <div className="agentReplyMeta">
      {copyText && <CopyButton text={copyText} />}
      {meta && <span className="agentTime">{meta}</span>}
    </div>
  );
}

/**
 * Binder から頼む会話のウィンドウ（_docs/ai-editing.md の「Binder から頼む」）。
 *
 * 送ると、メインウィンドウにバインダーを読み取り専用で開き直してもらい（1 通目だけ。ロックを外す）、
 * 設定のコマンド（外のエージェントの CLI）を起動して返事を待つ。2 通目からは続けるときの引数で起動する。
 * 返事が来たら、メインウィンドウは読み取り専用のまま読み直す（エージェントの変更が見える）。
 * 「新しい会話」かウィンドウを閉じると、メインウィンドウは書ける形で開き直し、記録を知らせる。
 * やり取りは Go がバインダーごとに記録する（RunAgent）。ウィンドウを閉じても消えず、開き直すと前のやり取りを並べ、続きから頼める。
 * 中身（前の話の内容）は CLI が覚えている。「新しい会話」で記録を消す。
 */
function AgentApp() {
  const { t } = useTranslation();

  // { role: 'user' | 'agent', text, status? }
  const [messages, setMessages] = useState([]);
  const [prompt, setPrompt] = useState("");
  const [running, setRunning] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  // 最初から前面に固定する（Go の OpenAgentWindow も AlwaysOnTop で開く）。メインウィンドウで見ながら話すので裏に回さない
  const [pin, setPin] = useState(true);
  // Markdown を HTML にする関数（marked を読み込むまでは null）
  const [render, setRender] = useState(null);
  // 読ませるフォルダ（バインダーごとにアプリの設定へ保存する。次に送るときから効く）。{ path, description }
  const [dirs, setDirs] = useState([]);
  const [dirsError, setDirsError] = useState("");
  // 説明を書いているフォルダ（札をクリックすると開く）。{ path, anchor, text }
  const [dirEdit, setDirEdit] = useState(null);
  // アプリ設定の AI アシスタントの一覧と、このバインダーで選んでいるものの ID（空は既定）。
  // 1 つ以上あればタイトルに出して選べる（1 つでも、何で動くかが見えるように出す）。選んだものはこの PC のアプリ設定に保存する（バインダーには残さない）
  const [agents, setAgents] = useState([]);
  const [agentId, setAgentId] = useState("");
  // 次に送る 1 通に添付するファイル（Go が会話の添付のフォルダへ写したもの）。{ path, name, size }
  const [files, setFiles] = useState([]);
  // 返事を待っている間か（落とした・貼り付けたファイルを受けない。入力欄と同じく、送り終えてから次の添付）
  const runningRef = useRef(false);
  // 写している最中の数（その間は送らない）
  const [attaching, setAttaching] = useState(0);
  const [filesError, setFilesError] = useState("");
  // 会話の 2 通目からか（続けるときの引数で起動する）。前の会話の記録があれば、開いたときから続き
  const startedRef = useRef(false);
  // 前の会話の記録を読む Promise。送るときは読み終えるのを待つ（読む前に送ると、新しい会話で前の記録を置き換えてしまう）
  const loadRef = useRef(Promise.resolve());
  const timerRef = useRef(null);
  const listRef = useRef(null);
  const inputRef = useRef(null);
  // IME で変換中か（Enter で送らない・フォーカスを動かさない）
  const composingRef = useRef(false);
  // IME の状態を戻すときに中継する隠した入力欄
  const relayRef = useRef(null);

  // 入力欄（送るボタンを含む下の段）の高さ。null は中身に合わせる。スプリットバーで決める
  const [inputHeight, setInputHeight] = useState(null);
  const inputBoxRef = useRef(null);
  const splitterRef = useRef(null);
  // ドラッグを始めたときの位置と高さ
  const splitStartRef = useRef(null);

  useEffect(() => () => clearInterval(timerRef.current), []);

  // スプリットバーのドラッグ。Pointer Capture でバーの外へ出ても追う
  const handleSplitDown = (e) => {
    e.preventDefault();
    splitStartRef.current = { y: e.clientY, height: inputBoxRef.current?.offsetHeight ?? 0 };
    splitterRef.current?.setPointerCapture?.(e.pointerId);
    document.body.style.cursor = 'row-resize';
    document.body.style.userSelect = 'none';
  };
  const handleSplitMove = (e) => {
    const start = splitStartRef.current;
    if (!start) return;
    const max = Math.max(INPUT_MIN_HEIGHT, window.innerHeight - INPUT_RESERVED);
    const h = start.height - (e.clientY - start.y);
    setInputHeight(Math.round(Math.min(max, Math.max(INPUT_MIN_HEIGHT, h))));
  };
  const handleSplitUp = () => {
    if (!splitStartRef.current) return;
    splitStartRef.current = null;
    document.body.style.cursor = '';
    document.body.style.userSelect = '';
  };

  useEffect(() => {
    loadMarked().then((m) => setRender(() => createMarkdown(m, t("agent.copy")))).catch(() => {});
    GetAgentDirs().then((d) => setDirs(d || [])).catch(() => {});
    // 前の会話（ウィンドウを閉じても、起動し直しても残っている）。読めなければ新しい会話から
    // 読み終える前に送ったものは、前のやり取りの後ろに並べる
    loadRef.current = GetAgentConversation().then((conv) => {
      const list = conversationMessages(conv, t);
      if (list.length > 0) {
        startedRef.current = true;
        setMessages((prev) => [...list, ...prev]);
      }
    }).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const loadAgent = () => {
      Promise.all([GetAgents(), GetBinderAgentID()]).then(([list, id]) => {
        const l = list || [];
        setAgents(l);
        // 一覧から消えたものを選んでいたら既定と同じに見せる（Go も既定で起動する）
        setAgentId(l.some((a) => a.id === id) ? id : "");
      }).catch(() => setAgents([]));
    };
    loadAgent();
    // アプリ設定で一覧を保存したとき
    return Events.On("binder:agent:changed", loadAgent);
  }, []);

  // 使う AI アシスタントを替える。次に送るときから効く（替えた直後の 1 通は新しい会話。Go の RunAgent が決める）
  const handleAgent = (id) => {
    const prev = agentId;
    setAgentId(id);
    SaveBinderAgentID(id).then(() => {
      // 左メニューの頼むボタンを出し直す
      Events.Emit('binder:agent:changed');
    }).catch((err) => {
      setAgentId(prev);
      push({ role: 'agent', text: '', status: parseError(err).body || String(err) });
    });
  };

  const saveDirs = (next) => {
    setDirsError("");
    SaveAgentDirs(next).then(() => GetAgentDirs()).then((d) => setDirs(d || []))
      .catch((err) => setDirsError(parseError(err).body || String(err)));
  };

  const handleAddDir = () => {
    SelectFolder(dirs[dirs.length - 1]?.path ?? "").then((d) => {
      if (d) saveDirs([...dirs, { path: d, description: "" }]);
    }).catch((err) => setDirsError(parseError(err).body || String(err)));
  };

  // 添付を写してもらい、次に送る 1 通の札に並べる。attach は写す呼び出し（AttachAgentFiles など）
  const addFiles = (attach) => {
    setFilesError("");
    setAttaching((n) => n + 1);
    return Promise.resolve().then(attach).then((list) => {
      const added = (Array.isArray(list) ? list : [list]).filter(Boolean);
      if (added.length > 0) setFiles((prev) => [...prev, ...added]);
    }).catch((err) => setFilesError(parseError(err).body || String(err)))
      .finally(() => setAttaching((n) => n - 1));
  };

  const attachPaths = (paths) => {
    if (!paths?.length || runningRef.current) return;
    addFiles(() => AttachAgentFiles(paths));
  };

  const handleSelectFiles = () => {
    SelectFiles().then((paths) => attachPaths(paths))
      .catch((err) => setFilesError(parseError(err).body || String(err)));
  };

  const handleRemoveFile = (file) => {
    setFiles((prev) => prev.filter((f) => f.path !== file.path));
    RemoveAgentFile(file.path).catch(() => {});
  };

  // ウィンドウに落としたファイル（Go の WindowFilesDropped が送る。data-file-drop-target の上に落としたものだけ）
  useEffect(() => Events.On("binder:agent:files", (event) => {
    const paths = Array.isArray(event?.data) ? event.data : [];
    attachPaths(paths.filter((p) => typeof p === 'string'));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }), []);

  // 入力欄に貼り付けたファイル（クリップボードの画像など）。文字も一緒にあるときは、いつもの貼り付け（文字）にする
  const handlePaste = (e) => {
    const cd = e.clipboardData;
    const list = Array.from(cd?.files || []);
    if (list.length === 0 || cd.getData?.('text/plain') || runningRef.current) return;
    e.preventDefault();
    const now = new Date();
    for (const f of list) {
      addFiles(() => readBase64(f).then((data) => AttachAgentData(pastedName(f, now), data)));
    }
  };

  // フォルダの説明（何のデータか）を保存する。頼むときにパスと一緒にエージェントへ渡す（Go の agentPrompt）
  const handleSaveDirDescription = () => {
    const edit = dirEdit;
    setDirEdit(null);
    if (!edit) return;
    const prev = dirs.find((d) => d.path === edit.path);
    if (!prev || (prev.description ?? "") === edit.text) return;
    saveDirs(dirs.map((d) => (d.path === edit.path ? { ...d, description: edit.text } : d)));
  };

  // ウィンドウが前面に戻ったら IME の状態を戻す（Windows WebView2 対策。エディタ本体の handleWindowFocus と同じ）。
  // 同じ欄の blur/focus では TSF の状態が戻らないので、一度隠した入力欄へ移してから入力欄へ戻す。
  // ボタンや札にあったとき（フォルダ・ファイルを選ぶダイアログから戻ったときなど）も、続けて打てるよう入力欄へ移す。
  // 別の欄に書いている途中・ポップオーバーやメニューを開いている間は動かさない
  useEffect(() => {
    const handleWindowFocus = () => {
      if (composingRef.current) return;
      const input = inputRef.current;
      const relay = relayRef.current;
      if (!input || !relay || input.disabled) return;
      const active = document.activeElement;
      if (active && active !== input && active !== relay
        && (active.matches('input, textarea, [contenteditable="true"]') || active.closest('.MuiModal-root'))) return;
      const start = input.selectionStart;
      const end = input.selectionEnd;
      relay.focus();
      requestAnimationFrame(() => {
        // 中継にいる間に打った文字は捨てる
        relay.value = '';
        // 戻す前に別の欄へ移っていれば奪い返さない
        if (document.activeElement !== relay) return;
        input.focus();
        input.setSelectionRange(start, end);
      });
    };
    return Events.On(AgentFocus, handleWindowFocus);
  }, []);

  // 返事が来て入力欄が使えるようになったら、入力欄へ戻す
  useEffect(() => {
    if (!running) inputRef.current?.focus();
  }, [running]);

  // フォルダの説明を閉じたら（保存・取り消し・外をクリック）、入力欄へ戻す。
  // MUI の既定では開いた札へ戻り、そのまま打っても入らない（Backspace は札を外してしまう）
  const dirEditing = dirEdit != null;
  const wasDirEditingRef = useRef(false);
  useEffect(() => {
    if (wasDirEditingRef.current && !dirEditing) inputRef.current?.focus();
    wasDirEditingRef.current = dirEditing;
  }, [dirEditing]);

  // 新しいやり取りが来たら下まで送る
  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [messages, running]);

  const push = (m) => setMessages((prev) => [...prev, m]);

  const changeRunning = (v) => {
    runningRef.current = v;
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
    if (!text || running || attaching > 0) return;
    // 添付はこの 1 通に付ける。CLI に渡らなかったとき（切り替えられない・起動できない）は次に送る分へ戻す
    const sending = files;
    // 時刻は Go の記録とは別にこの画面で取る（記録と数秒ずれることはあるが、開き直すと記録の時刻になる）
    push({ ...userMessage(text, sending), time: Date.now() });
    setPrompt("");
    setFiles([]);
    setFilesError("");
    setStopping(false);
    changeRunning(true);
    try {
      // 前の会話の記録を読み終えてから（続けるかが決まる）
      await loadRef.current;
      // 読み取り専用にしてもらい（済んでいれば何もしない）、メインウィンドウで見ているものを受け取る
      const hand = await request(AgentHandover);
      if (!hand.ok) {
        setFiles((prev) => [...sending, ...prev]);
        push({ role: 'agent', text: '', status: t("agent.handoverFailed"), time: Date.now() });
        return;
      }
      const target = hand.target || {};
      let res;
      try {
        res = await RunAgent(text, target.mode ?? "", target.id ?? "", target.selection ?? "", startedRef.current,
          sending.map((f) => f.path));
      } catch (err) {
        setFiles((prev) => [...sending, ...prev]);
        throw err;
      }
      startedRef.current = true;
      push(withTime(agentMessage(res, t), Date.now()));

      // エージェントの変更をメインウィンドウに出す
      Events.Emit(AgentReload);
    } catch (err) {
      push({ role: 'agent', text: '', status: parseError(err).body || String(err), time: Date.now() });
    } finally {
      changeRunning(false);
    }
  };

  const handleStop = () => {
    setStopping(true);
    StopAgent().catch(() => {});
  };

  // 新しい会話: 書ける形で開き直してもらい、やり取りとその記録を消す（次は新しい会話）。
  // ウィンドウを閉じるだけなら記録は残る（次に開いたときに続きから）。
  // 「会話を終える」だと、残したいときに押したくなる（× で消えると思っている）ので、次を始める名前にしている
  const handleNew = () => {
    Events.Emit(AgentEnd);
    startedRef.current = false;
    setMessages([]);
    // 添付のフォルダは記録と一緒に消える（まだ送っていない添付も）
    setFiles([]);
    setFilesError("");
    EndAgentConversation().catch((err) => push({ role: 'agent', text: '', status: parseError(err).body || String(err) }));
    // 押したボタンはやり取りが消えると無効になり、フォーカスがどこにも無くなる。続けて打てるよう入力欄へ移す
    inputRef.current?.focus();
  };

  const handlePin = () => {
    const p = !pin;
    setPin(p);
    Window.SetAlwaysOnTop(p);
  };

  const defaultAgent = agents[defaultAgentIndex(agents)];
  // 会話が始まったら使うものを替えさせない（替えた先は前のやり取りを知らないのに、画面には残って続きに見える）。
  // 替えるのは「新しい会話」で区切ってから。押せない間も、何で動いているかは見せたまま
  const agentLocked = running || messages.length > 0;
  // 返事の頭に出す名前。会話の間は替えられないので、今選んでいるもの（無ければ「AI アシスタント」）
  const currentAgent = agents.find((a) => a.id === agentId) ?? defaultAgent;
  const agentName = currentAgent ? agentLabel(currentAgent, t) : t("agent.title");

  return (
    // ウィンドウのどこに落としてもファイルを添付する（Wails は data-file-drop-target の上に落としたものだけを Go へ渡す）
    <div id="AgentApp" data-file-drop-target="" style={{ display: 'flex', flexDirection: 'column', height: '100vh', backgroundColor: 'var(--bg-app)', color: 'var(--text-primary)' }}>
      <Toolbar id="agentTitle" className="binderTitle" variant="dense" onDoubleClick={() => Window.ToggleMaximise()}>
        <Typography variant="body2" noWrap>{t("agent.title")}</Typography>
        {agents.length > 0 && (
          <Tooltip title={agentLocked ? t("agent.selectLocked") : ""}>
            <span className="agentSelect">
              <Select variant="standard" disableUnderline value={agentId} displayEmpty disabled={agentLocked}
                onChange={(e) => handleAgent(e.target.value)}
                inputProps={{ 'aria-label': t("agent.select") }}
                sx={{
                  ml: 1, fontSize: '13px', color: 'var(--text-muted)',
                  '& .MuiSelect-icon': { color: 'var(--text-muted)' },
                  // 押せない間も同じ色のまま（MUI の既定の disabled の色はテーマに合わない）。矢印だけ消す
                  '& .MuiSelect-select.Mui-disabled': { color: 'var(--text-muted)', WebkitTextFillColor: 'var(--text-muted)' },
                  '& .MuiSelect-icon.Mui-disabled': { display: 'none' },
                }}
                MenuProps={{ PaperProps: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)' } } }}>
                <MenuItem value="">{t("agent.selectDefault", { name: defaultAgent ? agentLabel(defaultAgent, t) : "" })}</MenuItem>
                {agents.map((a) => (
                  <MenuItem key={a.id} value={a.id}>{agentLabel(a, t)}</MenuItem>
                ))}
              </Select>
            </span>
          </Tooltip>
        )}
        <div style={{ flex: 1 }} />

        {/** 右のボタン群は少し間をあける */}
        <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
          <Tooltip title={t("agent.newConversation")}>
            <span>
              <IconButton size="small" color="inherit" aria-label="new" onClick={handleNew}
                disabled={running || messages.length === 0}>
                <AddCommentOutlinedIcon fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
          <IconButton id="pinBtn" className={pin ? "top" : ""} size="small" color="inherit" aria-label="pin" onClick={handlePin}>
            {pin
              ? <PushPinIcon fontSize="small" />
              : <PushPinOutlinedIcon fontSize="small" sx={{ transform: 'rotate(45deg)' }} />
            }
          </IconButton>
          {/** 閉じても会話は残る（前の作りでは消えていたので、バルーンで言う） */}
          <Tooltip title={t("agent.close")}>
            <IconButton size="small" color="inherit" aria-label="close" sx={{ mr: 1 }} onClick={() => Window.Close()}>
              <CloseIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      </Toolbar>

      {/** やり取り */}
      {/** 右端は Wails がウィンドウのサイズ変更に使う（Windows の枠の幅。数 px）。
           スクロールバーが右端にあると掴めないので、その分だけ内側へ寄せる */}
      <Box ref={listRef} data-testid="agent-messages"
        sx={{ flex: 1, minHeight: 0, overflowY: 'auto', p: 2, mr: '8px', display: 'flex', flexDirection: 'column', gap: 2.5 }}>
        {/** まだやり取りが無いときの言葉（送ると消える） */}
        {messages.length === 0 && !running && (
          <Typography variant="body2" data-testid="agent-welcome"
            sx={{ m: 'auto', px: 2, textAlign: 'center', color: 'var(--text-muted)' }}>
            {t("agent.welcome")}
          </Typography>
        )}
        {messages.map((m, i) => (m.role === 'user'
          // 自分の言葉は右寄せの吹き出し。送った時刻を吹き出しの右下の外に
          ? (
            <Box key={i} className="agentUserTurn">
              <Box data-role="user" className="agentUser">
                <Typography component="div" variant="body2"
                  sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', userSelect: 'text' }}>
                  {m.text}
                </Typography>
              </Box>
              {/** 添付したファイルは吹き出しの下に札で */}
              {m.files?.length > 0 && (
                <Box className="agentUserFiles">
                  {m.files.map((f) => <FileChip key={f.path} file={f} />)}
                </Box>
              )}
              <Box className="agentUserMeta">
                <CopyButton text={m.text} />
                {m.time != null && <span className="agentTime">{formatTime(m.time)}</span>}
              </Box>
            </Box>
          )
          // 返事は吹き出しにせず、名前を頭に置いて全幅の地の文で（長い Markdown が窮屈にならないように）。
          // 時刻・かかった時間・コピーは、自分の言葉と同じく下に置く
          : (
            <Box key={i} className="agentTurn">
              <AgentName name={agentName} />
              <Box data-role="agent" className="agentBody">
                {m.status && (
                  <Typography variant="body2" sx={{ color: 'var(--accent-red)', mb: m.text ? 0.5 : 0 }}>{m.status}</Typography>
                )}
                {m.text && <AgentReply text={m.text} render={render} />}
              </Box>
              <ReplyMeta meta={replyMeta(m, messages[i - 1])} copyText={m.text} />
            </Box>
          )))}
        {running && (
          <Box className="agentTurn">
            <AgentName name={agentName} running />
            <Box className="agentBody" sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
              <CircularProgress size={14} sx={{ color: 'var(--accent-blue)' }} />
              <Typography variant="body2" sx={{ color: 'var(--text-muted)' }}>{t("agent.running", { time: formatElapsed(elapsed) })}</Typography>
            </Box>
          </Box>
        )}
      </Box>

      {/** やり取りと入力欄の間のスプリットバー。上へ引くと入力欄が大きくなる。ダブルクリックで元の（中身に合わせる）高さへ */}
      <div ref={splitterRef} id="agentSplitter" data-testid="agent-splitter"
        onPointerDown={handleSplitDown} onPointerMove={handleSplitMove} onPointerUp={handleSplitUp} onPointerCancel={handleSplitUp}
        onDoubleClick={() => setInputHeight(null)} />

      {/** 次に送る 1 通に添付するファイル（あるときだけ。× で外す） */}
      {(files.length > 0 || attaching > 0 || filesError) && (
        <Box data-testid="agent-files"
          sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 0.5, px: 1.5, pt: 0.5, flexShrink: 0 }}>
          {files.map((f) => <FileChip key={f.path} file={f} onDelete={() => handleRemoveFile(f)} />)}
          {attaching > 0 && <CircularProgress size={12} sx={{ color: 'var(--text-muted)' }} />}
          {filesError && <Typography variant="body2" sx={{ color: 'var(--accent-red)', fontSize: '11px' }}>{filesError}</Typography>}
        </Box>
      )}

      {/** 読ませるフォルダ（入力欄の上に、名前の札で控えめに並べる。カーソルを当てるとフルパス） */}
      <Box data-testid="agent-dirs"
        sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 0.5, px: 1.5, pt: 0.25, flexShrink: 0 }}>
        {/** 説明のあるフォルダは、札の絵を変え、バルーンにパスと一緒に出す */}
        {dirs.map((d) => (
          <Tooltip key={d.path} title={d.description
            ? <span style={{ whiteSpace: 'pre-wrap' }}>{d.path}{"\n\n"}{d.description}</span>
            : d.path}>
            <Chip size="small" variant="outlined" label={dirLabel(d.path)}
              aria-label={d.path}
              data-described={d.description ? "true" : undefined}
              icon={d.description ? <SnippetFolderOutlinedIcon /> : <FolderOutlinedIcon />}
              onClick={(e) => setDirEdit({ path: d.path, anchor: e.currentTarget, text: d.description ?? "" })}
              onDelete={() => saveDirs(dirs.filter((x) => x.path !== d.path))}
              sx={{
                height: '20px', fontSize: '11px', color: 'var(--text-muted)', borderColor: 'var(--border-subtle)',
                '& .MuiChip-icon': { fontSize: '14px', color: 'var(--text-muted)' },
                '& .MuiChip-deleteIcon': { fontSize: '14px', color: 'var(--text-muted)' },
              }} />
          </Tooltip>
        ))}
        <Tooltip title={t("agent.addDir")}>
          <IconButton size="small" aria-label="add" onClick={handleAddDir} sx={{ p: '2px', color: 'var(--text-muted)' }}>
            <CreateNewFolderOutlinedIcon sx={{ fontSize: '16px' }} />
          </IconButton>
        </Tooltip>
        <Tooltip title={t("agent.attach")}>
          <span>
            <IconButton size="small" aria-label="attach" onClick={handleSelectFiles} disabled={running}
              sx={{ p: '2px', color: 'var(--text-muted)' }}>
              <AttachFileIcon sx={{ fontSize: '16px', transform: 'rotate(45deg)' }} />
            </IconButton>
          </span>
        </Tooltip>
        {dirsError && <Typography variant="body2" sx={{ color: 'var(--accent-red)', fontSize: '11px' }}>{dirsError}</Typography>}
      </Box>

      {/** フォルダの説明。外をクリック・Esc は保存しない。Ctrl+Enter で保存。
           閉じるアニメーションの間は透明な幕が残り、すぐに入力欄をクリックすると幕が受けてフォーカスが外れるので、閉じ始めたら幕に受けさせない */}
      <Popover open={dirEditing} anchorEl={dirEdit?.anchor} onClose={() => setDirEdit(null)} disableRestoreFocus
        anchorOrigin={{ vertical: 'top', horizontal: 'left' }} transformOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        slotProps={{ root: { style: dirEditing ? undefined : { pointerEvents: 'none' } }, paper: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)', p: 1.5, width: 360, maxWidth: 'calc(100vw - 32px)' } } }}>
        {dirEdit && (
          <Box data-testid="agent-dir-edit" sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Typography variant="body2" sx={{ fontSize: '11px', color: 'var(--text-muted)', wordBreak: 'break-all' }}>{dirEdit.path}</Typography>
            <TextField multiline minRows={2} maxRows={8} fullWidth size="small" autoFocus
              label={t("agent.dirDescription")}
              value={dirEdit.text}
              onChange={(e) => setDirEdit({ ...dirEdit, text: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && !e.nativeEvent?.isComposing) {
                  e.preventDefault();
                  handleSaveDirDescription();
                }
              }} />
            <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
              <Button size="small" onClick={() => setDirEdit(null)}>{t("common.cancel")}</Button>
              <Button size="small" variant="contained" onClick={handleSaveDirDescription}>{t("common.save")}</Button>
            </Box>
          </Box>
        )}
      </Popover>

      {/** 入力。送る・止めるボタンは入力欄の右下に重ねる（文字がボタンの下に潜らないよう、右に余白を取る） */}
      {/** スプリットバーで高さを決めたら、入力欄はその高さいっぱいに広げる（決めるまでは中身に合わせて 2〜8 行） */}
      <Box ref={inputBoxRef} data-testid="agent-input"
        className={inputHeight != null ? "agentInput fixed" : "agentInput"}
        sx={{
          position: 'relative', px: 1.5, pb: 1.5, pt: 0.75, flexShrink: 0, boxSizing: 'border-box',
          // ウィンドウを縮めても、やり取りが少しは見えるように
          maxHeight: `calc(100vh - ${INPUT_RESERVED}px)`,
        }}
        // ドラッグの間ずっと変わるので sx（クラスを作る）でなく style に置く
        style={inputHeight != null ? { height: `${inputHeight}px` } : undefined}>
        <TextField
          multiline
          minRows={2}
          maxRows={8}
          fullWidth
          size="small"
          className="agentPrompt"
          value={prompt}
          disabled={running}
          onChange={(e) => setPrompt(e.target.value)}
          inputRef={inputRef}
          onKeyDown={(e) => {
            // Enter で送る（Shift+Enter は改行）。IME の変換を確定する Enter では送らない
            if (e.key !== 'Enter' || e.shiftKey) return;
            if (composingRef.current || e.nativeEvent?.isComposing || e.keyCode === 229) return;
            e.preventDefault();
            handleSend();
          }}
          onPaste={handlePaste}
          onCompositionStart={() => { composingRef.current = true; }}
          onCompositionEnd={() => { composingRef.current = false; }}
          inputProps={{ 'aria-label': t("agent.prompt") }}
        />
        {/** IME の状態を戻すときの中継（エディタ本体と同じ。readOnly にしない） */}
        <input
          ref={relayRef}
          type="text"
          tabIndex={-1}
          aria-hidden="true"
          autoComplete="off"
          style={{ position: 'fixed', top: '-9999px', left: '-9999px', width: 0, height: 0, opacity: 0, pointerEvents: 'none' }}
        />
        {running ? (
          <Tooltip title={t("agent.stop")}>
            <span className="agentPromptAction">
              <IconButton aria-label="stop" className="agentRoundButton stop" onClick={handleStop} disabled={stopping}>
                <StopIcon />
              </IconButton>
            </span>
          </Tooltip>
        ) : (
          <Tooltip title={t("agent.run")}>
            <span className="agentPromptAction">
              <IconButton aria-label="send" className="agentRoundButton" onClick={handleSend} disabled={!prompt.trim() || attaching > 0}>
                <KeyboardReturnIcon />
              </IconButton>
            </span>
          </Tooltip>
        )}
      </Box>
    </div>
  );
}

export default AgentApp;
