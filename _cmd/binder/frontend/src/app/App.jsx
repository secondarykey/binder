import { useState, useContext, useEffect, useRef } from 'react';
import { useNavigate, useLocation } from 'react-router';
import Menu from './Menu.jsx';
import Content from './Content.jsx';
import BootSplash from './BootSplash.jsx';
import CommitModal from '../dialogs/CommitModal.jsx';
import PublishModal from '../dialogs/PublishModal.jsx';
import SettingModal from '../dialogs/SettingModal.jsx';
import BinderModal from '../dialogs/BinderModal.jsx';
import BranchHistoryModal from './BranchHistoryModal.jsx';

import { Box, Toolbar, Typography, IconButton, Tooltip, Dialog, DialogTitle, DialogActions } from '@mui/material';
import EditNoteIcon from '@mui/icons-material/EditNote';
import VisibilityIcon from '@mui/icons-material/Visibility';
import { ActionButton } from '../dialogs/components/ActionButton';
import StorageIcon from '@mui/icons-material/Storage';
import ViewSidebarIcon from '@mui/icons-material/ViewSidebar';
import ArrowBackIosNewIcon from '@mui/icons-material/ArrowBackIosNew';
import ArrowForwardIosIcon from '@mui/icons-material/ArrowForwardIos';
import PushPinIcon from '@mui/icons-material/PushPin';
import PushPinOutlinedIcon from '@mui/icons-material/PushPinOutlined';
import CropSquareIcon from '@mui/icons-material/CropSquare';
import MinimizeIcon from '@mui/icons-material/Minimize';
import CloseIcon from '@mui/icons-material/Close';

import { Events, Window } from '@wailsio/runtime';
import { GetPath, GetConfig, GetVersionInfo, CloseBinder, LoadBinder, LoadBinderReadOnly, CheckCompat, Convert, SaveLastData, GetAutoSave, AutoSave, GetModifiedIds, TakeDoctorReport, ExistData } from '../../bindings/binder/api/app';
import { SavePosition, Terminate, OpenSyslogWindow, CloseAgentWindow } from '../../bindings/main/window';
import { flushSave } from '../components/editor/editor-save';
import { answer, AgentHandover, AgentReload, AgentEnd, AgentClosed } from '../agentBridge';

import Event, { EventContext, useEventListener } from "../Event";
import Message, { SystemMessage } from '../Message';
import { parseError } from '../error';
import { ReadOnlyContext, CodeOpenedElsewhere, readOnlyClickAction } from '../readOnly';
import { doctorReportMessage } from './doctorReport';
import ConvertDialog, { NeedUpdateDialog, TooOldDialog, BinderTooOldDialog } from '../dialogs/components/ConvertDialog';
import MarkedScript from '../components/editor/engines/Marked';
import { editorHistory, editorHistoryURL } from '../components/editor/Component';
import MermaidScript from '../components/editor/engines/Mermaid';
import { mermaidUrlChanged } from '../engineInit';

import '../assets/App.css';
import "../language";
import { useTranslation } from 'react-i18next'

var intervalId = undefined;
var autoSaveIntervalId = undefined;
// 自動保存ループの世代トークン（非同期セットアップのレース対策）
var autoSaveGen = 0;

/**
 * バインダーごとの最後に開いたデータをメモリ上で保持する。
 * アプリ実行中のみ有効（永続化しない）。
 */
const binderLastData = new Map();
let currentBinderDir = null;
// 開いているバインダーが読み取り専用か（_docs/readonly-open.md）。
// タイマーや終了処理から見るため、state とは別に持つ
let currentReadOnly = false;
// Binder から頼む会話のために読み取り専用で開き直したバインダー（会話を終えたら書ける形で開き直す）。
// 会話していなければ null。_docs/ai-editing.md の「Binder から頼む」
let agentBinderDir = null;
// 読んである mermaid がどのバインダーのものか。同じバインダーを開き直すとき（読み取り専用 ⇄ 編集・
// AI アシスタントの返事のあと・ホームから戻ったとき）は、CDN の指定が変わっていなければ読み直さない
let mermaidBinderDir = null;

// バインダーを開いてから mermaid（約 5MB）を先読みするまでの間（ms）。
// 開いた直後は最初のプレビュー（本文の取得・marked）と取り合うので、少し待ってから手が空いたときに読む。
// 図のあるものを開いたときは parse() が待たずに読み始め、先読みはそれに相乗りする（ensureInit）
const MermaidWarmUpDelay = 1500;

function warmUpMermaid() {
  setTimeout(() => {
    const idle = window.requestIdleCallback || ((fn) => setTimeout(fn, 0));
    // バインダーが閉じていれば何も読まない（engineInit.js の initMermaid）
    idle(() => { MermaidScript.ensureInit().catch(() => {}); });
  }, MermaidWarmUpDelay);
}

/**
 * アプリケーション全体
 * @returns
 */
function App() {

  const {t} = useTranslation();

  const evt = useContext(EventContext)
  const nav = useNavigate();
  const location = useLocation();

  // 非テンプレートエディタルートでのみサイドバートグルを表示する
  const isNonTemplateEditor = /^\/editor\/(?!template)/.test(location.pathname);

  // バインダー未選択画面（履歴、新規作成、リモート）かどうか
  const isBinderOpenScreen = ['/', '/file/new', '/file/remote'].includes(location.pathname);

  //文書名（ページタイトル: ノート名・画面名など）
  const [pageTitle, setPageTitle] = useState("");
  //開いているBinder名
  const [binderName, setBinderName] = useState("");
  //アプリバージョンラベル（バインダー未選択画面で表示）
  const [appVersionLabel, setAppVersionLabel] = useState("Binder");
  const [pin, setPin] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [commitModalOpen, setCommitModalOpen] = useState(false);
  const [commitModalFilter, setCommitModalFilter] = useState(null);
  // 閉じる確認モーダル経由で実行する保留中のアクション（'exit' | 'home' | null）
  const [pendingClose, setPendingClose] = useState(null);
  const [publishModalOpen, setPublishModalOpen] = useState(false);
  const [publishModalTemplate, setPublishModalTemplate] = useState(null);
  const [publishModalSubtree, setPublishModalSubtree] = useState(null);
  const [settingModalOpen, setSettingModalOpen] = useState(false);
  const [binderModalOpen, setBinderModalOpen] = useState(false);
  const [branchModalOpen, setBranchModalOpen] = useState(false);
  const [convertOpen, setConvertOpen] = useState(false);
  const [needUpdateOpen, setNeedUpdateOpen] = useState(false);
  const [tooOldOpen, setTooOldOpen] = useState(false);
  const [binderTooOldOpen, setBinderTooOldOpen] = useState(false);
  const [pendingDir, setPendingDir] = useState("");
  const [compatVersions, setCompatVersions] = useState({ appVersion: "", binderVersion: "", minAppVersion: "", minBinderVersion: "" });
  // 起動してから、自動オープンのバインダーを開き終える（または開かないと決まる）まで true
  const [booting, setBooting] = useState(true);
  // 自動オープンで開いているバインダー（スプラッシュに名前を出す）
  const [bootDir, setBootDir] = useState("");
  // nav() の画面の切り替えは遅れて届く（react-router が startTransition で包む）。nav の直後に booting を
  // 解除すると先に履歴一覧（"/"）が描かれるので、URL が変わって届いてから解除する
  const showSplash = booting && isBinderOpenScreen;
  // 開いている途中のバインダー。履歴一覧の行に印を出し、開き終えるまで次を受け付けない
  // （続けて押すと、同じバインダーを 2 回開く）。続けて呼ばれたときにすぐ分かるよう ref でも持つ
  const [openingDir, setOpeningDir] = useState("");
  const openingRef = useRef(false);
  const startOpening = (dir) => {
    if (openingRef.current) return false;
    openingRef.current = true;
    setOpeningDir(dir);
    return true;
  };
  // 開けなかった・確かめるダイアログを出す: ホームの画面に戻す
  const stopOpening = () => {
    openingRef.current = false;
    setOpeningDir("");
    setBooting(false);
  };
  // 開けたら、エディタの URL が届いてから解除する（showSplash と同じ理由）。
  // 同じページを開き直したときも URL の state（restoredAt）が変わるので、location を見る
  useEffect(() => {
    if (!isBinderOpenScreen) stopOpening();
  }, [location]);
  const [devMode, setDevMode] = useState(false);
  // 読み取り専用で開いているか。ReadOnlyContext で配下の部品へ配る
  const [readOnly, setReadOnly] = useState(false);
  // 読み取り専用で、相手が閉じた（ロックが外れた）ときの「開き直しますか？」
  const [reopenConfirmOpen, setReopenConfirmOpen] = useState(false);
  // AI アシスタントに渡しているか（鍵のボタンのツールチップを変える）。agentBinderDir と同じものを画面用に持つ
  const [agentDir, setAgentDir] = useState(null);
  const changeAgentDir = (dir) => {
    agentBinderDir = dir;
    setAgentDir(dir);
  };
  const lentToAgent = readOnly && !!agentDir;

  // CompatStatus 定数（Go 側の CompatStatus と一致）
  const CompatOK = 0;
  const CompatNeedConvert = 1;
  const CompatNeedUpdate = 2;
  const CompatVersionOnly = 3;
  const CompatTooOld = 4;
  const CompatNotBinder = 5;
  const CompatBinderTooOld = 6;

  // バインダーを開く共通処理（CheckCompat付き）
  // openLastData=true の場合、起動後に前回開いたデータに遷移する
  const openBinder = (dir, openLastData = false) => {
    if (!startOpening(dir)) return;
    CheckCompat(dir).then((result) => {
      setCompatVersions({ appVersion: result.appVersion, binderVersion: result.binderVersion, minAppVersion: result.minAppVersion || "", minBinderVersion: result.minBinderVersion || "" });
      switch (result.status) {
        case CompatNotBinder:
          stopOpening();
          evt.showErrorMessage(t("convert.notBinder"));
          break;
        case CompatNeedConvert:
          stopOpening();
          setPendingDir(dir);
          setConvertOpen(true);
          break;
        case CompatNeedUpdate:
          stopOpening();
          setPendingDir(dir);
          setNeedUpdateOpen(true);
          break;
        case CompatVersionOnly:
          // スキーマ移行不要なバージョンアップ: ダイアログなしで静かに更新して開く
          Convert(dir).then(() => {
            loadBinder(dir, openLastData);
          }).catch((err) => {
            // 別の Binder が開いていると Convert もロックに当たる。スキーマは同じなので読み取り専用なら開ける
            stopOpening();
            showOpenError(err, dir, openLastData);
          });
          break;
        case CompatTooOld:
          stopOpening();
          setTooOldOpen(true);
          break;
        case CompatBinderTooOld:
          stopOpening();
          setBinderTooOldOpen(true);
          break;
        default:
          loadBinder(dir, openLastData);
          break;
      }
    }).catch((err) => {
      stopOpening();
      evt.showErrorMessage(err);
    });
  };

  // 自動保存ループを（再）設定する。
  // 設定が有効な場合のみ、間隔（分）ごとに AutoSave を実行する。
  // バインダーが開かれている時だけ保存し、保存があればスナックバーで通知する。
  const setupAutoSave = () => {
    // 既存タイマーを破棄
    if (autoSaveIntervalId !== undefined) {
      clearInterval(autoSaveIntervalId);
      autoSaveIntervalId = undefined;
    }
    // 世代トークン。GetAutoSave() が非同期で解決する間に再設定やアンマウントが
    // 起きた場合（StrictMode の二重マウント等）、古い呼び出しがタイマーを生成して
    // 追跡外で動き続ける（＝古い間隔が残る）のを防ぐ。
    const gen = ++autoSaveGen;
    GetAutoSave().then((a) => {
      // 自分より新しい設定呼び出し・アンマウントで世代が進んでいたら破棄
      if (gen !== autoSaveGen) return;
      if (!a || !a.enabled) return;
      const minutes = a.intervalMinutes > 0 ? a.intervalMinutes : 30;
      // 念のため二重生成を防ぐ
      if (autoSaveIntervalId !== undefined) {
        clearInterval(autoSaveIntervalId);
      }
      autoSaveIntervalId = setInterval(function () {
        // 読み取り専用では記録しない
        if (!currentBinderDir || currentReadOnly) return;
        AutoSave().then((n) => {
          if (n > 0) {
            // ツリーの未記録強調・エディタのコミットボタンを更新
            evt.commitDone();
            evt.showSuccessMessage(t("setting.autoSaved", { num: n }));
          }
        }).catch(() => {
          // 自動保存の失敗はユーザ操作を妨げないため通知しない（syslogに記録される）
        });
      }, minutes * 60 * 1000);
    }).catch(() => {});
  };

  // 開けなかったときのエラーを出す。別の Binder が開いているときは「読み取り専用で開く」ボタンを付ける
  const showOpenError = (err, dir, openLastData = false) => {
    const msg = Message.createMessage("error", err);
    if (parseError(err).code === CodeOpenedElsewhere) {
      msg.action = {
        label: t("readOnly.open"),
        icon: <VisibilityIcon fontSize="small" />,
        onClick: () => { if (startOpening(dir)) loadBinder(dir, openLastData, true); },
      };
    }
    evt.showMessage(msg);
  };

  // LoadBinder を呼んでエディタに遷移する
  // openLastData=true の場合、前回開いたデータに遷移する
  // asReadOnly=true の場合、読み取り専用で開く（LoadBinderReadOnly）
  // onLoaded は開けたときに呼ぶ（読み直したことを知らせるなど）
  // 開けたら true、開けなければ false で解決する Promise を返す
  const loadBinder = (dir, openLastData = false, asReadOnly = false, onLoaded = undefined) => {
    // 別のバインダーへ移るときは、頼む会話のウィンドウを閉じる（会話は開いていたバインダーのもの）
    if (currentBinderDir && dir !== currentBinderDir) {
      changeAgentDir(null);
      CloseAgentWindow().catch(() => {});
    }
    // 切り替え前のバインダーの現在ページをメモリに保存
    if (currentBinderDir) {
      const m = location.pathname.match(/^\/editor\/([^/]+)\/(.+)$/);
      if (m) {
        const mode = m[1] === 'assets' ? 'asset' : m[1];
        binderLastData.set(currentBinderDir, { mode, id: m[2] });
      }
    }

    // バインダー切り替え時にスクリプトエンジン・エディタ履歴をリセット。
    // mermaid は同じバインダーなら捨てない（開いたあとで CDN の指定が変わっていたら捨てる）
    const sameMermaid = mermaidBinderDir !== null && dir === mermaidBinderDir;
    MarkedScript.reset();
    if (!sameMermaid) {
      MermaidScript.reset();
      mermaidBinderDir = null;
    }
    editorHistory.clear();
    const load = asReadOnly ? LoadBinderReadOnly : LoadBinder;
    return load(dir).then((href) => {
      if (!sameMermaid) return href;
      // エディタが図を描く前に確かめる（古い指定の mermaid で描かないように）
      return mermaidUrlChanged().catch(() => true).then((changed) => {
        if (changed) MermaidScript.reset();
        return href;
      });
    }).then((href) => {
      mermaidBinderDir = dir;
      // marked エンジンを起動直後にバックグラウンドで先読み（ウォームアップ）。
      // 初回ノート描画のクリティカルパス上で init()（CDN/vendor 読込 + プラグイン適用）を
      // 走らせると数百ms かかるため、エディタのマウントと並行して温めておく。
      // バインダーロード後に呼ぶことで GetConfig / GetPlugins が現在のバインダーで解決する。
      MarkedScript.ensureInit().catch(() => {});
      // mermaid は図を開くまで要らないので、最初のプレビューのあとに温める
      warmUpMermaid();
      evt.changeAddress(href);
      currentBinderDir = dir;
      currentReadOnly = asReadOnly;
      setReadOnly(asReadOnly);
      onLoaded?.();

      // 開いたときに整合性を修復していたら知らせる（外部のツールで編集した後の書き損じ等）
      TakeDoctorReport().then((report) => {
        const msg = doctorReportMessage(report, t, () => evt.openBranchModal());
        if (msg) {
          evt.showMessage(msg);
        }
      }).catch(() => {});

      // スプラッシュはここでは解除しない（エディタ route が届いたら外れる。showSplash）
      // 開き直したあとは今見ているページへ戻ることが多い（AI アシスタントの返事のあと・会話を終えたとき・読み取り専用の読み直し）。
      // 同じ URL ではエディタが本文を読み直さないので、restoredAt を付けて読み直させる（binder:restored と同じ）
      const navEditor = (p) => {
        nav(p, { state: { restoredAt: Date.now() } });
      };

      const navIndex = () => {
        navEditor("/editor/note/index");
        SaveLastData("note", "index").catch(() => {});
      };

      // メモリ上の記録を優先し、なければ永続化された記録、それもなければindex
      // ナビゲート先を SaveLastData で同期し、histories[0] と lastNoteId の不整合を防ぐ
      const mem = binderLastData.get(dir);
      if (mem) {
        // 開き直すあいだに消えていたら（AI アシスタントが消したなど）index へ。確かめられなければそのまま戻る
        ExistData(mem.mode, mem.id).catch(() => true).then((exists) => {
          if (!exists) {
            binderLastData.delete(dir);
            navIndex();
            return;
          }
          const urlType = mem.mode === 'asset' ? 'assets' : mem.mode;
          navEditor("/editor/" + urlType + "/" + mem.id);
          evt.selectTreeNode(mem.id);
          SaveLastData(mem.mode, mem.id).catch(() => {});
        });
      } else if (openLastData) {
        GetPath().then((path) => {
          const dataType = path?.lastDataType;
          const dataId = path?.lastNoteId;
          if (dataType && dataId) {
            const urlType = dataType === 'asset' ? 'assets' : dataType;
            navEditor("/editor/" + urlType + "/" + dataId);
            evt.selectTreeNode(dataId);
          } else {
            navEditor("/editor/note/index");
            SaveLastData("note", "index").catch(() => {});
          }
        }).catch(() => {
          navEditor("/editor/note/index");
          SaveLastData("note", "index").catch(() => {});
        });
      } else {
        navEditor("/editor/note/index");
        SaveLastData("note", "index").catch(() => {});
      }
      return true;
    }).catch((err) => {
      stopOpening();
      showOpenError(err, dir, openLastData);
      return false;
    });
  };

  // 読み取り専用で開いているバインダーを読み直す（相手の Binder の変更を見る）。今見ているページに戻る
  const reloadReadOnly = () => {
    if (currentBinderDir) {
      loadBinder(currentBinderDir, false, true, () => evt.showSuccessMessage(t("readOnly.reloaded")));
    }
  };

  // 編集できるように開き直す。相手がまだ開いていれば「別の Binder で開かれています」になり、読み取り専用のまま残る
  // 確かめている間に AI アシスタントへ渡していたら、開き直さない
  const reopenWritable = () => {
    if (!currentBinderDir) return;
    if (agentBinderDir === currentBinderDir) {
      reloadReadOnly();
      return;
    }
    openBinder(currentBinderDir);
  };

  // 左メニューの鍵のボタン: 相手がまだ開いていれば読み直す。
  // 相手が閉じていれば（ロックが外れていれば）、編集できるように開き直すかを聞く。
  // AI アシスタントに渡している間は読み直すだけ（書ける形に戻すのは会話を終えたとき）
  const handleReadOnlyClick = () => {
    if (!currentBinderDir) return;
    const lent = !!agentBinderDir && agentBinderDir === currentBinderDir;
    readOnlyClickAction(currentBinderDir, { lentToAgent: lent }).then((action) => {
      if (action === 'confirm') {
        setReopenConfirmOpen(true);
      } else {
        reloadReadOnly();
      }
    });
  };

  const handleConvertConfirm = () => {
    setConvertOpen(false);
    const dir = pendingDir;
    setPendingDir("");
    if (!startOpening(dir)) return;

    Convert(dir).then(() => {
      evt.showSuccessMessage(t("convert.success"));
      loadBinder(dir);
    }).catch((err) => {
      stopOpening();
      evt.showErrorMessage(t("convert.error", { error: err }));
    });
  };

  const handleConvertCancel = () => {
    setConvertOpen(false);
    setPendingDir("");
  };

  // Binder名を GetConfig() から取得してセット
  const loadBinderName = () => {
    GetConfig().then((conf) => {
      setBinderName(conf.name);
    }).catch(() => {
      // バインダー未選択時はエラーを無視
    });
  };

  //文書名（ページタイトル）変更イベント
  useEventListener(Event.ReloadTitle, (obj) => setPageTitle(obj));

  //Binder名を編集保存したときのイベント
  useEventListener(Event.ReloadBinderTitle, (obj) => setBinderName(obj));

  //サイドバーの開閉状態を同期
  useEventListener(Event.ShowMenu, (flag) => setSidebarOpen(flag));

  //コミットモーダルを開く
  useEventListener(Event.OpenCommitModal, (data) => {
    setCommitModalFilter(data ?? null);
    setCommitModalOpen(true);
  });

  //設定モーダルを開く
  useEventListener(Event.OpenSettingModal, () => setSettingModalOpen(true));

  //バインダー編集モーダルを開く
  useEventListener(Event.OpenBinderModal, () => setBinderModalOpen(true));

  //公開一覧モーダルを開く
  useEventListener(Event.OpenPublishModal, (data) => {
    setPublishModalTemplate(data ?? null);
    setPublishModalOpen(true);
  });

  //サブツリー公開モーダルを開く
  useEventListener(Event.OpenPublishSubtreeModal, (data) => {
    setPublishModalSubtree(data ?? null);
    setPublishModalOpen(true);
  });

  //ブランチ変更モーダルを開く
  useEventListener(Event.OpenBranchModal, () => setBranchModalOpen(true));

  // Binder から頼む会話のウィンドウ（AgentApp.jsx）からの頼み（agentBridge.js）。
  // 描画ごとに作り直して、最新の location・loadBinder を使う
  const agentHandlers = useRef({});
  agentHandlers.current = {
    // 読み取り専用で開き直してロックを外し、見ているノート・図とエディタで選んでいる範囲を返す。
    // 済んでいれば（2 通目から）開き直さない。別の Binder が開いていて読み取り専用のときもそのまま返す（binder-mcp は読むだけになる）
    handover: async () => {
      const dir = currentBinderDir;
      if (!dir) return { ok: false };
      const m = location.pathname.match(/^\/editor\/(note|diagram)\/(.+)$/);
      let selection = "";
      const area = document.getElementById("editor");
      if (m && area && typeof area.selectionStart === "number" && area.selectionEnd > area.selectionStart) {
        selection = area.value.substring(area.selectionStart, area.selectionEnd);
      }
      const target = m ? { mode: m[1], id: m[2], selection } : {};
      if (currentReadOnly) return { ok: true, target };

      // 入力のあと保存を待っている本文を保存し、未記録の変更を記録する（エージェントの記録に混ぜない）
      await flushSave();
      const n = await AutoSave();
      if (n > 0) evt.commitDone();
      const ok = await loadBinder(dir, false, true);
      if (ok) changeAgentDir(dir);
      return { ok, target };
    },
    // 返事が来たら、読み取り専用のまま読み直してエージェントの変更を出す
    reload: () => {
      if (agentBinderDir && agentBinderDir === currentBinderDir && currentReadOnly) {
        loadBinder(agentBinderDir, false, true);
      }
    },
    // 会話を終えた・ウィンドウを閉じた: 書ける形で開き直す（外部の記録の知らせが出る）
    end: () => {
      const dir = agentBinderDir;
      changeAgentDir(null);
      if (dir && dir === currentBinderDir && currentReadOnly) {
        loadBinder(dir, false, false);
      }
    },
  };
  useEffect(() => {
    const offs = [
      answer(AgentHandover, () => agentHandlers.current.handover()),
      Events.On(AgentReload, () => agentHandlers.current.reload()),
      Events.On(AgentEnd, () => agentHandlers.current.end()),
      Events.On(AgentClosed, () => agentHandlers.current.end()),
    ];
    return () => offs.forEach((off) => off());
  }, []);


  //バインダーを開く（CheckCompat付き）
  useEventListener(Event.OpenBinder, (dir) => openBinder(dir));

  //バインダーを開いたとき（アドレス変更時）にBinder名を再取得
  useEventListener(Event.ChangeAddress, () => loadBinderName());

  useEffect(() => {

    // 履歴ウィンドウでの復元完了通知: 対象ファイルをエディタで開き直す
    // 同じURLにいる場合でも強制再読み込みするため、state に restoredAt タイムスタンプを付与する
    const cleanupRestored = Events.On("binder:restored", (event) => {
      const { typ, id } = event.data ?? {};
      if (typ && id) {
        nav(`/editor/${typ}/${id}`, { state: { restoredAt: Date.now() } });
        evt.selectTreeNode(id);
      }
    });

    // 検索ウィンドウからのナビゲーション通知
    const cleanupSearch = Events.On("binder:search:navigate", (event) => {
      const { typ, id, query } = event.data?.[0] ?? event.data ?? {};
      if (typ && id) {
        nav(`/editor/${typ}/${id}`, { state: { restoredAt: Date.now(), searchQuery: query || "" } });
        evt.selectTreeNode(id);
      }
    });

    // プレビューウィンドウ内のバインダー内リンクからのナビゲーション通知
    const cleanupLink = Events.On("binder:link:navigate", (event) => {
      const { url, id } = event.data?.[0] ?? event.data ?? {};
      if (url) {
        nav(url, { state: { restoredAt: Date.now() } });
        if (id) evt.selectTreeNode(id);
      }
    });

    // プレビューウィンドウのコンテキストメニューからの戻る/進む
    // （エディタ閲覧履歴はメインウィンドウが持つため、こちらで辿る）
    const cleanupHistoryNav = Events.On("binder:editor:historyNav", (event) => {
      const { dir } = event.data?.[0] ?? event.data ?? {};
      const entry = dir === "forward" ? editorHistory.goForward() : editorHistory.goBack();
      if (entry) nav(editorHistoryURL(entry));
    });

    // プレビューウィンドウから、バインダー設定を開く（スクリプトを止めた知らせから）
    const cleanupBinderSetting = Events.On("binder:binderSetting:open", () => {
      Window.Focus().catch(() => {});
      evt.openBinderModal();
    });

    //アプリバージョンを取得してタイトル用ラベルを生成
    GetVersionInfo().then((info) => {
      let label = "Binder " + info.version;
      if (info.label) {
        label += "+" + info.label;
      }
      if (info.dev) {
        label += " DEV";
      }
      setAppVersionLabel(label);
      setDevMode(info.dev);
    }).catch(() => {});

    //パス設定を取得し、「起動時にバインダーを開く」が有効かつ履歴があれば自動的に開く
    GetPath().then((path) => {
      if (path?.runWithOpen) {
        const h = path.histories;
        if (h && h.length > 0) {
          // 自動オープン: 開けたら showSplash の useEffect、開けなければ stopOpening が booting を解除する
          setBootDir(h[0]);
          openBinder(h[0], !!path.openWithItem);
          return;
        }
      }
      // 自動オープンしない場合は履歴一覧を表示する
      setBooting(false);
    }).catch((err) => {
      setBooting(false);
      evt.showErrorMessage(err);
    });

    if (intervalId !== undefined) {
      clearInterval(intervalId);
    }

    //定期処理を実行
    intervalId = setInterval(function () {
      //メニュー表示、メニュー位置、スプリット位置
      SavePosition();
    }, 60 * 1000);

    // 自動保存ループを設定し、設定変更通知で再設定する
    setupAutoSave();
    const cleanupAutoSave = Events.On("binder:autosave:changed", () => {
      setupAutoSave();
    });

    const handleKeyDown = (e) => {
      if (e.key === 'F12') {
        e.preventDefault();
        OpenSyslogWindow().catch(() => {});
      }
    };
    document.addEventListener('keydown', handleKeyDown);

    return () => {
      document.removeEventListener('keydown', handleKeyDown);
      cleanupRestored();
      cleanupSearch();
      cleanupLink();
      cleanupHistoryNav();
      cleanupBinderSetting();
      cleanupAutoSave();
      // 世代を進めて、保留中の setupAutoSave().then がタイマーを生成しないようにする
      autoSaveGen++;
      if (autoSaveIntervalId !== undefined) {
        clearInterval(autoSaveIntervalId);
        autoSaveIntervalId = undefined;
      }
    };

    /**
     * リロード周りのバグ時のデバッグ
    window.addEventListener('beforeunload', function(event) {
      console.log(event)
      event.preventDefault();
      console.log("beforeload")
    })
    window.addEventListener('popstate', function(event) {
      event.preventDefault();
      console.log("popstate")
    })
    window.addEventListener('hashchange', function(event) {
      event.preventDefault();
      console.log("hashchange")
    })
     */

  }, []);

  /**
   * ホームボタンクリック: バインダーを閉じてトップへ移動
   */
  // バインダーを閉じてトップへ移動する（保存・確認を伴わない実処理）
  const closeAndGoHome = () => {
    changeAgentDir(null);
    CloseAgentWindow().catch(() => {});
    CloseBinder().then(() => {
      currentReadOnly = false;
      setReadOnly(false);
      setPageTitle("");
      setBinderName("");
      nav("/");
    }).catch((err) => {
      evt.showErrorMessage(err);
    });
  };

  // 確認モード: 未記録の変更があれば確認モーダルを出し、無ければそのまま proceed する。
  // 変更が無いのに空の一覧モーダルを出す（コミットすると「変更なし」エラーになる）煩わしさを避ける。
  const confirmCloseOrProceed = (pending, proceed) => {
    GetModifiedIds().then((ids) => {
      if (ids && ids.length > 0) {
        setPendingClose(pending);
        setCommitModalFilter(null);
        setCommitModalOpen(true);
      } else {
        proceed();
      }
    }).catch(() => proceed());
  };

  const handleClickHome = () => {
    // ホームに戻る前に現在のバインダーの表示ページをメモリに保存
    if (currentBinderDir) {
      const m = location.pathname.match(/^\/editor\/([^/]+)\/(.+)$/);
      if (m) {
        const mode = m[1] === 'assets' ? 'asset' : m[1];
        binderLastData.set(currentBinderDir, { mode, id: m[2] });
      }
      currentBinderDir = null;
    }
    // 読み取り専用では記録しないので、確認も自動保存もせずに閉じる
    if (currentReadOnly) {
      closeAndGoHome();
      return;
    }
    GetAutoSave().then((a) => {
      if (a && a.onLeave && a.confirmOnClose) {
        // 「一覧に戻る時に保存」が確認モード: 未記録があれば一覧を出し、無ければそのまま一覧へ
        confirmCloseOrProceed('home', closeAndGoHome);
        return;
      }
      if (a && a.onLeave) {
        // 「離れる時に保存」: 閉じる前に全体コミットする（current が nil になる前）
        AutoSave().then((n) => {
          if (n > 0) {
            evt.commitDone();
            evt.showSuccessMessage(t("setting.autoSaved", { num: n }));
          }
        }).catch(() => {}).finally(closeAndGoHome);
        return;
      }
      closeAndGoHome();
    }).catch(() => {
      closeAndGoHome();
    });
  }

  const handlePin = () => {
    var p = !pin;
    Window.SetAlwaysOnTop(p);
    setPin(p);
  }

  const handleMin = () => {
    Window.Minimise();
  }

  const handleMax = () => {
    Window.ToggleMaximise();
  }

  // アプリ終了（Go側で OnClose 等を処理）
  const doTerminate = () => {
    Terminate().catch((err) => {
      console.warn(err);
    });
  };

  //終了処理
  const handleExit = () => {
    if (currentReadOnly) {
      doTerminate();
      return;
    }
    GetAutoSave().then((a) => {
      if (a && a.onClose && a.confirmOnClose && currentBinderDir) {
        // 「終了時に保存」が確認モード: 未記録があれば一覧を出してから終了、無ければそのまま終了
        confirmCloseOrProceed('exit', doTerminate);
        return;
      }
      doTerminate();
    }).catch(() => {
      doTerminate();
    });
  }

  var pinClass = pin ? "top" : "";
  var sidebarClass = sidebarOpen ? "open" : "";

  return (
    <ReadOnlyContext.Provider value={readOnly}>
    <div id="App">

      {/** 全幅タイトルバー */}
      <Toolbar id="mainTitle" className="binderTitle" onDoubleClick={handleMax}>

        {/** 左セクション: ホームボタン + Binder名 + サイドバー開閉 */}
        <Box sx={{ display: 'flex', alignItems: 'center', flex: 1, minWidth: 0 }}>

          {/** ストレージボタン: バインダーを閉じてトップへ戻る */}
          <Tooltip title={t("app.home")} placement="right">
          <IconButton id="storageBtn" className={devMode ? "dev" : ""} size="small" color="inherit" aria-label="home" sx={{ mr: 1, ml: '-2px' }} onClick={handleClickHome}>
            <StorageIcon fontSize="small" />
          </IconButton>
          </Tooltip>

          <Typography variant="body1" component="div" noWrap sx={{ cursor: 'default' }}>
            {showSplash ? "" : isBinderOpenScreen ? appVersionLabel : binderName}
          </Typography>
          {/** サイドバー開閉: ツリー画面（非テンプレートエディタ）のみ表示 */}
          {isNonTemplateEditor && (
            <IconButton id="sidebarBtn" className={sidebarClass} size="small" color="inherit" aria-label="toggle sidebar" sx={{ ml: 1 }} onClick={() => evt.toggleSidebar()}>
              <ViewSidebarIcon fontSize="small" />
            </IconButton>
          )}
          {/** 履歴ナビゲーション: エディタ画面のみ表示 */}
          {isNonTemplateEditor && (
            <>
              <Tooltip title={t("editor.historyBack")} placement="bottom">
                <span>
                  <IconButton size="small" color="inherit" aria-label="history back"
                    disabled={!editorHistory.canGoBack()}
                    sx={{ ml: 0.5, padding: '4px', '&.Mui-disabled': { opacity: 0.3, color: 'inherit' } }}
                    onClick={() => {
                      const entry = editorHistory.goBack();
                      if (entry) nav(editorHistoryURL(entry));
                    }}
                  >
                    <ArrowBackIosNewIcon sx={{ fontSize: '14px' }} />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title={t("editor.historyForward")} placement="bottom">
                <span>
                  <IconButton size="small" color="inherit" aria-label="history forward"
                    disabled={!editorHistory.canGoForward()}
                    sx={{ padding: '4px', '&.Mui-disabled': { opacity: 0.3, color: 'inherit' } }}
                    onClick={() => {
                      const entry = editorHistory.goForward();
                      if (entry) nav(editorHistoryURL(entry));
                    }}
                  >
                    <ArrowForwardIosIcon sx={{ fontSize: '14px' }} />
                  </IconButton>
                </span>
              </Tooltip>
            </>
          )}
        </Box>

        {/** 中央セクション: 文書名（ノート名・画面名） */}
        <Typography variant="body1" component="div" noWrap sx={{ textAlign: 'center', px: 1, cursor: 'default' }}>
          {pageTitle}
        </Typography>

        {/** 右セクション: ウィンドウ操作ボタン */}
        <Box sx={{ display: 'flex', alignItems: 'center', flex: 1, justifyContent: 'flex-end', gap: 2, mr: 0.5 }}>
          {/** ピン留め */}
          <IconButton id="pinBtn" className={pinClass} size="small" color="inherit" aria-label="pin" onClick={handlePin}>
            {pin
              ? <PushPinIcon fontSize="small" />
              : <PushPinOutlinedIcon fontSize="small" sx={{ transform: 'rotate(45deg)' }} />
            }
          </IconButton>
          {/** 最小化 */}
          <IconButton size="small" color="inherit" aria-label="minimum" onClick={handleMin}>
            <MinimizeIcon fontSize="small" />
          </IconButton>
          {/** 最大化 */}
          <IconButton size="small" color="inherit" aria-label="maximize" onClick={handleMax}>
            <CropSquareIcon sx={{ fontSize: '14px' }} />
          </IconButton>
          {/** アプリ終了（右端に8px余白） */}
          <IconButton size="small" color="inherit" aria-label="close" sx={{ mr: 1 }} onClick={handleExit}>
            <CloseIcon fontSize="small" />
          </IconButton>
        </Box>

      </Toolbar>

      {/** タイトルバー下のメインエリア（左メニュー＋コンテンツ） */}
      <div id="mainArea">
        {/** 起動してから開き終えるまでは、ホームの画面（左メニュー・履歴一覧）を出さずスプラッシュだけにする */}
        {showSplash ? (
          <BootSplash dir={bootDir} />
        ) : (
          <>
            {/** 左メニュー部 */}
            <Menu onReadOnlyClick={handleReadOnlyClick} lentToAgent={lentToAgent} />
            {/** メイン表示 */}
            <Content openingDir={openingDir} />
          </>
        )}
      </div>

      {/** コミットモーダル */}
      <CommitModal open={commitModalOpen} filterIds={commitModalFilter} onClose={() => {
        setCommitModalOpen(false);
        setCommitModalFilter(null);
        // 閉じる確認モーダル経由（コミット成功でもキャンセルでも）保留中のアクションを実行
        if (pendingClose) {
          const action = pendingClose;
          setPendingClose(null);
          if (action === 'exit') {
            doTerminate();
          } else if (action === 'home') {
            closeAndGoHome();
          }
        }
      }} />

      {/** 公開一覧モーダル */}
      <PublishModal open={publishModalOpen} template={publishModalTemplate} filterIds={publishModalSubtree} onClose={() => { setPublishModalOpen(false); setPublishModalTemplate(null); setPublishModalSubtree(null); }} />

      {/** 設定モーダル */}
      <SettingModal open={settingModalOpen} onClose={() => setSettingModalOpen(false)} />

      {/** バインダー編集モーダル */}
      <BinderModal open={binderModalOpen} onClose={() => setBinderModalOpen(false)} />


      {/** ブランチ変更 + 全体履歴モーダル */}
      <BranchHistoryModal open={branchModalOpen} onClose={() => setBranchModalOpen(false)} />

      {/** データ移行確認ダイアログ */}
      <ConvertDialog
        open={convertOpen}
        appVersion={compatVersions.appVersion}
        binderVersion={compatVersions.binderVersion}
        onCancel={handleConvertCancel}
        onConfirm={handleConvertConfirm}
      />

      {/** アプリ更新が必要なダイアログ */}
      <NeedUpdateDialog
        open={needUpdateOpen}
        appVersion={compatVersions.appVersion}
        binderVersion={compatVersions.binderVersion}
        onClose={() => { setNeedUpdateOpen(false); setPendingDir(""); }}
        onForceOpen={() => {
          setNeedUpdateOpen(false);
          const dir = pendingDir;
          setPendingDir("");
          if (startOpening(dir)) loadBinder(dir);
        }}
      />

      {/** アプリが古すぎて開けないダイアログ */}
      <TooOldDialog
        open={tooOldOpen}
        appVersion={compatVersions.appVersion}
        minAppVersion={compatVersions.minAppVersion}
        onClose={() => setTooOldOpen(false)}
      />

      {/** バインダーの形式が古すぎて開けないダイアログ */}
      <BinderTooOldDialog
        open={binderTooOldOpen}
        binderVersion={compatVersions.binderVersion}
        minBinderVersion={compatVersions.minBinderVersion}
        onClose={() => setBinderTooOldOpen(false)}
      />

      {/** 読み取り専用: 相手が閉じたので開き直すか */}
      <Dialog open={reopenConfirmOpen} onClose={() => setReopenConfirmOpen(false)}
        PaperProps={{ style: { backgroundColor: "var(--bg-surface)", color: "var(--text-primary)" } }}>
        <DialogTitle>{t("readOnly.unlocked")}</DialogTitle>
        <DialogActions>
          <ActionButton variant="cancel" label={t("common.cancel")} icon={<CloseIcon />}
            onClick={() => setReopenConfirmOpen(false)} />
          <ActionButton variant="confirm" label={t("readOnly.reopen")} icon={<EditNoteIcon />}
            onClick={() => { setReopenConfirmOpen(false); reopenWritable(); }} />
        </DialogActions>
      </Dialog>

      {/** 別コンポーネントメッセージ */}
      <SystemMessage />
    </div>
    </ReadOnlyContext.Provider>
  );
}

/**
 * コンポーネント非表示
 * @returns
 */
export function Hidden() {
  return <></>;
}

// 各種モード。実体は src/mode.js（エディタの部品が App.jsx を import して循環しないよう分けた）
export { Mode } from "../mode";

export default App
