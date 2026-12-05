import { useState, useEffect, useRef, useContext } from 'react';
import { Routes, Route, useNavigate, useLocation } from "react-router";

import { IconButton, Paper, Divider, Tooltip } from '@mui/material';
import SettingsIcon from '@mui/icons-material/Settings';
import ViewQuiltIcon from '@mui/icons-material/ViewQuilt';
import CommitIcon from '@mui/icons-material/Commit';
import PublishIcon from '@mui/icons-material/Publish';
import HistoryIcon from '@mui/icons-material/History';
import AutoAwesomeIcon from '@mui/icons-material/AutoAwesome';
import FileMenu from './FileMenu';
import BinderTree from '../components/BinderTree';

import { SettingsApplications, LibraryBooks as LibraryBooksIcon, Search as SearchIcon } from '@mui/icons-material';
import LockIcon from '@mui/icons-material/Lock';
import { useReadOnly } from '../readOnly';
import { OpenSearchWindow, OpenAgentWindow } from '../../bindings/main/window';
import { GetBinderAgent } from '../../bindings/binder/api/app';
import { Events } from '@wailsio/runtime';
import TemplateTree from './TemplateTree';

import Event, { EventContext, useEventListener } from '../Event';

import "../language";
import { useTranslation } from 'react-i18next'
import "../assets/Menu.css";

{/** Binderのアイコン */ }
function BinderSVGIcon(props) {
  return (<>
    <svg viewBox="0 0 320 320" width={props.width} height={props.height}>
      <defs>
        <g id="binder">
          <rect width="100" height="320" rx="5" xy="5" fill={props.fill} />

          <rect x="10" y="30" width="80" height="35" rx="2" xy="2" fill={props.contents} />
          <rect x="10" y="90" width="80" height="35" rx="2" xy="2" fill={props.contents} />
          <circle cx="50" cy="250" r="20" fill={props.contents} />
        </g>
      </defs>

      <use href="#binder" transform="translate(0,0)"></use>
      <use href="#binder" transform="translate(110,0)"></use>
      <use href="#binder" transform="translate(220,0)"></use>
    </svg>
  </>);
}

/*
 * 操作用のメニュー
 * <pre>
 * 基本操作のアイコンを左側に表示、
 * 他ツリーやメニューを他のコンポーネントで行う
 * </pre>
 * @param {*} props
 * onClose=>閉じる際に呼び出される
 * onChangeMode=> モード変更時に呼び出される
 * @returns
 */
function Menu(props) {

  const {t} = useTranslation();

  //使い方
  const evt = useContext(EventContext)
  const nav = useNavigate();
  const location = useLocation();
  // 読み取り専用では、書き込むための画面（テンプレート設定・未記録一覧・未公開一覧）を出さない
  const readOnly = useReadOnly();

  // エディタルートでは Editor 内部でツリーを管理するため #menu を非表示にする
  const isEditorRoute = /^\/editor\//.test(location.pathname);
  const isTemplateActive = /^\/template\//.test(location.pathname) || /^\/editor\/template\//.test(location.pathname);
  const isBinderActive = /^\/editor\//.test(location.pathname) && !isTemplateActive;

  //メニュー非表示用のクラス
  const [menuClasses, setMenuClasses] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  // Binder から頼む（_docs/ai-editing.md）。開いているバインダーで使うもののコマンドが設定されているときだけボタンを出す
  const [agentReady, setAgentReady] = useState(false);
  // イベントハンドラ内で最新の開閉状態を参照するための ref
  const menuOpenRef = useRef(true);

  // エディタルートから離脱した際に #menu を開いた状態へリセットする。
  // エディタルートでは #menu が非表示のため、menuClasses が "hideMenu" のまま
  // 残ると他の画面で #menu が非表示になってしまうのを防ぐ。
  useEffect(() => {
    if (!isEditorRoute) {
      setMenuClasses("");
      menuOpenRef.current = true;
    }
  }, [isEditorRoute]);

  /**
   * メニューを開く
   */
  const handleMenuOpen = () => {
    menuOpenRef.current = true;
    setMenuClasses("")
    evt.showMenu(true);
  }
  /**
   * メニューを閉じる
   */
  const handleMenuClose = () => {
    menuOpenRef.current = false;
    setMenuClasses("hideMenu")
    evt.showMenu(false);
  }

  /**
   * 初期処理
   */
  // サイドバー開閉トグル
  useEventListener(Event.ToggleSidebar, () => {
    if (menuOpenRef.current) {
      handleMenuClose();
    } else {
      handleMenuOpen();
    }
  });

  const loadAgent = () => {
    GetBinderAgent().then((a) => setAgentReady(!!a?.program?.trim())).catch(() => setAgentReady(false));
  };
  useEffect(() => {
    loadAgent();
    // アプリ設定で保存したときと、会話のウィンドウで使うものを替えたとき
    const off = Events.On("binder:agent:changed", loadAgent);
    return () => off();
  }, []);
  // 別のバインダーを開いたとき（使うものはバインダーごとに違う）
  useEventListener(Event.ChangeAddress, loadAgent);

  useEffect(() => {
    const offOpen = Events.On("binder:search:open", () => setSearchOpen(true));
    const offClose = Events.On("binder:search:close", () => setSearchOpen(false));
    return () => { offOpen(); offClose(); };
  }, []);

  const handleClickTree = () => {
    nav("/editor/note/index");
  }

  /**
   * バインダー設定を開く（モーダルで表示）
   */
  const handleClickBinderSetting = () => {
    evt.openBinderModal();
  }

  /**
   * 更新一覧（モーダルで開く）
   */
  const handleClickModified = () => {
    evt.openCommitModal();
  }

  /**
   * 公開一覧（モーダルで開く）
   */
  const handleClickPublish = () => {
    evt.openPublishModal();
  }

  /**
   * 全体履歴（ブランチ・取り込み含む）をモーダルで開く
   */
  const handleClickHistory = () => {
    evt.openBranchModal();
  }

  /**
   * テンプレート設定
   */
  const handleClickTemplate = () => {
    nav("/template/view");
  }

  /**
   * 全体の設定を開く（モーダルで表示）
   */
  const handleSettingClick = () => {
    evt.openSettingModal();
  }

  //router の定義用に書いておく
  var tempTree = <TemplateTree />

  //バインダーが開いている時のみ表示するコンポーネント
  const OpenBinderComponent = () => {
    return (
      <>
        {/** BinderTree */}
        <Tooltip title={t("menu.binder")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="binder" onClick={handleClickTree}
            sx={{ backgroundColor: isBinderActive ? 'var(--bg-button)' : 'transparent', '& svg': { color: isBinderActive ? 'var(--accent-primary)' : 'inherit' } }}>
            <LibraryBooksIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {/** Search  */}
        <Tooltip title={t("menu.search")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="search" onClick={() => OpenSearchWindow()}
            sx={{ backgroundColor: searchOpen ? 'var(--bg-button)' : 'transparent', '& svg': { color: searchOpen ? 'var(--accent-primary)' : 'inherit' } }}>
            <SearchIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {!readOnly && (<>
        {/** Template */}
        <Tooltip title={t("menu.template")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="content" onClick={handleClickTemplate}
            sx={{ backgroundColor: isTemplateActive ? 'var(--bg-button)' : 'transparent', '& svg': { color: isTemplateActive ? 'var(--accent-primary)' : 'inherit' } }}>
            <ViewQuiltIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {/** AI アシスタント（会話のウィンドウを開く）。テンプレートと未記録一覧の間に、区切りで挟んだ段を設ける。
             外のエージェントの CLI が書くので、読み取り専用では出さない。コマンドが未設定なら段ごと出さない */}
        {agentReady && (<>
        <Divider flexItem sx={{ borderColor: 'var(--border-primary)', mx: '6px' }} />
        <Tooltip title={t("menu.agent")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="agent" onClick={() => OpenAgentWindow()}>
            <AutoAwesomeIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>
        </>)}

        {/** Divider */}
        <Divider flexItem sx={{ borderColor: 'var(--border-primary)', mx: '6px' }} />

        {/** Modified  */}
        <Tooltip title={t("menu.commit")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="setting" onClick={handleClickModified}>
            <CommitIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {/** Publish  */}
        <Tooltip title={t("menu.publish")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="setting" onClick={handleClickPublish}>
            <PublishIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>
        </>)}

        {/** Divider */}
        <Divider flexItem sx={{ borderColor: 'var(--border-primary)', mx: '6px' }} />

        {/** History（全体履歴・ブランチ・取り込み） */}
        <Tooltip title={t("menu.history")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="history" onClick={handleClickHistory}>
            <HistoryIcon fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {/** Binder Setting */}
        <Tooltip title={t("menu.config")} placement="right">
          <IconButton className="leftButton" size="small" edge="start" color="inherit" aria-label="setting" onClick={handleClickBinderSetting}>
            <SettingsApplications fill="white" className="leftIcon" />
          </IconButton>
        </Tooltip>

        {/** 読み取り専用（_docs/readonly-open.md）。バインダー設定の下に少し空けて黄色で出す。
             押すと読み直す。相手が閉じていれば、編集できるように開き直すかを聞く（App.jsx の handleReadOnlyClick）。
             AI アシスタントに渡している間（props.lentToAgent）は読み直すだけなので、ツールチップでそれを伝える */}
        {readOnly && (
          <Tooltip title={t(props.lentToAgent ? "readOnly.agentTooltip" : "readOnly.tooltip")} placement="right">
            <IconButton className="leftButton" size="small" edge="start" aria-label="read only"
              onClick={() => props.onReadOnlyClick?.()}
              sx={{ mt: '12px' }}>
              {/** 色は svg に付ける（style.css の .MuiSvgIcon-root が svg に --icon-color を付けるので、ボタンの色は届かない） */}
              <LockIcon className="leftIcon" sx={{ color: 'var(--accent-yellow, #f2d024) !important' }} />
            </IconButton>
          </Tooltip>
        )}
      </>);
  }

  return (
    <>
      {/** 固定メニューの箇所 */}
      <Paper id="binderMenu">

        {/** Binderが開いている時のみ処理できないか？ */}

        <Routes>
          <Route path={"/"} element={<></>} />
          <Route path={"/file/*"} element={<></>} />
          <Route path="*" element={<OpenBinderComponent />} />
        </Routes>

        {/** Settingsのボタン */}
        <Tooltip title={t("menu.setting")} placement="right">
          <IconButton id="settingButton" className="leftButton" edge="start" color="inherit" aria-label="setting" onClick={handleSettingClick}>
            <SettingsIcon className="leftIcon" />
          </IconButton>
        </Tooltip>

      </Paper>

      {/** エディタルートでは Editor 内部でツリーを管理するため非表示にする。
           BinderTree はエディタ内に別インスタンスがあるため、二重マウントを避けるよう
           エディタルート時はアンマウントする。 */}
        {!isEditorRoute && (
        <Paper id="menu" className={menuClasses}>

          {/** メニューの中身 */}
          <Paper id="leftContent">

            <Routes>

              {/** 複数指定のコンポーネントを作成 */}
              <Route path={"/"} element={<> <FileMenu /> </>} />
              <Route path={"/file/*"} element={<> <FileMenu /> </>} />
              <Route path={"/template/*"} element={tempTree} />

              <Route path="*" element={<>
                <BinderTree />
              </>} />

            </Routes>

          </Paper>

        </Paper>
        )}
    </>
  );
}


export default Menu;
