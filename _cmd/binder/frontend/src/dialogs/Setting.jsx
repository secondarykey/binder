import { useEffect, useState, useContext } from "react";

import { Accordion, AccordionDetails, AccordionSummary, Box, Button, FormControl, FormLabel, FormControlLabel, IconButton, InputAdornment, List, ListItemButton, ListItemIcon, ListItemText, MenuItem, Paper, Select, Switch, TextField, Typography } from "@mui/material";
import DeleteIcon from '@mui/icons-material/Delete';
import AddIcon from '@mui/icons-material/Add';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { GetPath, SavePath, GetTheme, SetTheme, GetLanguage, SetLanguage, GetFont, GetAllowedCDNs, SaveAllowedCDNs, GetTreeDisplayMode, SetTreeDisplayMode, GetTreeExpandTargets, SetTreeExpandTargets, GetAutoSave, SaveAutoSave, GetPreviewScrollbar, SetPreviewScrollbar, GetGit, SaveGit } from "../../bindings/binder/api/app";
import { GetThemeList, GetLanguageList } from "../../bindings/binder/api/shared/shared";
import { Events } from '@wailsio/runtime';
import { OpenFileDialog } from "../../bindings/main/window";
import CheckIcon from '@mui/icons-material/Check';
import FolderIcon from '@mui/icons-material/Folder';

import { EventContext } from "../Event";
import { useDialogMessage } from './components/DialogError';
import SnippetSetting from "./SnippetSetting";
import EditorSetting from "./EditorSetting";
import AgentSetting from "./AgentSetting";
import LicenseSetting from "./LicenseSetting";
import AppPluginSetting from "./AppPluginSetting";
import { ActionButton } from './components/ActionButton';
import "../language";
import { useTranslation } from 'react-i18next';
import { applyTheme } from '../theme';
import { loadLanguage } from '../language';

/**
 * アプリ設定
 * @param {*} props
 * @returns
 */
function Setting({ isModal, ...props }) {

  const evt = useContext(EventContext)
  const { showError } = useDialogMessage();
  const {t, i18n} = useTranslation();

  const [activeSection, setActiveSection] = useState("basic");

  const [pathDefault, setPathDefault] = useState("");
  const [pathRunWith, setPathRunWith] = useState(true);
  const [pathOpenWith, setPathOpenWith] = useState(false);
  const [theme, setThemeState] = useState(
    document.documentElement.dataset.theme || 'dark'
  );
  const [themeList, setThemeList] = useState([]);
  const [langList, setLangList] = useState([]);
  const [treeDisplayMode, setTreeDisplayMode] = useState("commit");
  const [treeExpandTargets, setTreeExpandTargets] = useState(false);
  const [previewScrollbar, setPreviewScrollbar] = useState(true);
  const [allowedCDNs, setAllowedCDNs] = useState([]);
  const [newDomain, setNewDomain] = useState("");

  // 自動保存
  const [autoSaveEnabled, setAutoSaveEnabled] = useState(true);
  const [autoSaveInterval, setAutoSaveInterval] = useState(30);
  const [autoSaveOnClose, setAutoSaveOnClose] = useState(true);
  const [autoSaveOnLeave, setAutoSaveOnLeave] = useState(false);
  const [autoSaveConfirm, setAutoSaveConfirm] = useState(false);

  // 新規バインダーの既定値（Git）。普段は折りたたんでおく
  const [binderDefaultsOpen, setBinderDefaultsOpen] = useState(false);
  const [gitBranch, setGitBranch] = useState("");
  const [gitWorkBranch, setGitWorkBranch] = useState("");
  const [gitName, setGitName] = useState("");
  const [gitMail, setGitMail] = useState("");

  useEffect(() => {

    if (!isModal) evt.changeTitle(t("setting.title"))
    GetPath().then((p) => {

      setPathDefault(p.default);
      setPathRunWith(p.runWithOpen);
      setPathOpenWith(p.openWithItem);

    }).catch((err) => {
      showError(err);
    });
    GetTheme().then((t) => {
      setThemeState(t || 'dark');
    }).catch(() => {});
    GetLanguage().then((lang) => {
      if (lang) i18n.changeLanguage(lang);
    }).catch(() => {});

    // テーマ・言語の一覧を動的に取得
    GetThemeList().then((list) => {
      setThemeList(list || []);
    }).catch(() => {});
    GetLanguageList().then((list) => {
      setLangList(list || []);
    }).catch(() => {});
    GetAllowedCDNs().then((cdns) => {
      setAllowedCDNs(cdns || []);
    }).catch(() => {});
    GetTreeDisplayMode().then((mode) => {
      setTreeDisplayMode(mode || 'commit');
    }).catch(() => {});
    GetTreeExpandTargets().then((v) => {
      setTreeExpandTargets(!!v);
    }).catch(() => {});
    GetPreviewScrollbar().then((v) => {
      setPreviewScrollbar(!!v);
    }).catch(() => {});
    GetAutoSave().then((a) => {
      if (a) {
        setAutoSaveEnabled(!!a.enabled);
        setAutoSaveInterval(a.intervalMinutes > 0 ? a.intervalMinutes : 30);
        setAutoSaveOnClose(!!a.onClose);
        setAutoSaveOnLeave(!!a.onLeave);
        setAutoSaveConfirm(!!a.confirmOnClose);
      }
    }).catch(() => {});
    GetGit().then((git) => {
      if (git) {
        setGitBranch(git.branch || "");
        setGitWorkBranch(git.workBranch || "");
        setGitName(git.name || "");
        setGitMail(git.mail || "");
      }
    }).catch(() => {});
  }, []);

  const handleThemeChange = (e) => {
    const next = e.target.value;
    setThemeState(next);
    applyTheme(next);
    SetTheme(next).then(() => {
      // テーマ変更後にそのテーマのフォント設定を取得して全画面に通知
      GetFont(next).then((f) => {
        if (f) Events.Emit('binder:editor:fontChanged', f);
      }).catch(() => {});
    }).catch((err) => {
      showError(err);
    });
  };

  const handleTreeDisplayModeChange = (e) => {
    const mode = e.target.value;
    setTreeDisplayMode(mode);
    SetTreeDisplayMode(mode).catch((err) => {
      showError(err);
    });
  };

  const handleTreeExpandTargetsChange = (e) => {
    const v = e.target.checked;
    setTreeExpandTargets(v);
    SetTreeExpandTargets(v).catch((err) => {
      showError(err);
    });
  };

  const handlePreviewScrollbarChange = (e) => {
    const v = e.target.checked;
    setPreviewScrollbar(v);
    SetPreviewScrollbar(v).then(() => {
      // 開いているエディタ／プレビューウィンドウへ即時反映を通知
      Events.Emit('binder:preview:scrollbarChanged', v);
    }).catch((err) => {
      showError(err);
    });
  };

  const handleLanguageChange = (e) => {
    const lang = e.target.value;
    loadLanguage(lang);
    SetLanguage(lang).catch((err) => {
      showError(err);
    });
  };

  const handleSave = () => {

    var path = {};
    path.default = pathDefault;
    path.runWithOpen = pathRunWith;
    path.openWithItem = pathOpenWith;

    const interval = autoSaveInterval > 0 ? autoSaveInterval : 30;
    // 確認は終了保存/一覧保存の補足なので、どちらもOFFなら確認もOFFに正規化する
    const confirm = autoSaveConfirm && (autoSaveOnClose || autoSaveOnLeave);
    const autoSave = { enabled: autoSaveEnabled, intervalMinutes: interval, onClose: autoSaveOnClose, onLeave: autoSaveOnLeave, confirmOnClose: confirm };

    const git = { branch: gitBranch, workBranch: gitWorkBranch, name: gitName, mail: gitMail };

    Promise.all([SavePath(path), SaveAutoSave(autoSave), SaveGit(git)]).then(() => {
      // 自動保存ループの再設定をメインウィンドウへ通知
      Events.Emit('binder:autosave:changed', autoSave);
      evt.showSuccessMessage(t("common.updated"));
    }).catch((err) => {
      showError(err);
    });
  }

  const handleSelectDefaultPath = () => {
    OpenFileDialog(false, pathDefault).then((dir) => {
      if (dir) setPathDefault(dir);
    }).catch((err) => {
      showError(err);
    });
  };

  const handleAddDomain = () => {
    const domain = newDomain.trim().toLowerCase();
    if (!domain || allowedCDNs.includes(domain)) return;
    const updated = [...allowedCDNs, domain];
    setAllowedCDNs(updated);
    setNewDomain("");
    SaveAllowedCDNs(updated).then(() => {
      evt.showSuccessMessage(t("common.updated"));
    }).catch((err) => showError(err));
  };

  const handleRemoveDomain = (domain) => {
    const updated = allowedCDNs.filter((d) => d !== domain);
    setAllowedCDNs(updated);
    SaveAllowedCDNs(updated).then(() => {
      evt.showSuccessMessage(t("common.updated"));
    }).catch((err) => showError(err));
  };

  const handleSwitch = (e, caller) => {
    caller(e.target.checked);
  }

  const menuItems = [
    { key: "basic", label: t("setting.basic") },
    { key: "editor", label: t("setting.editor") },
    { key: "snippet", label: t("setting.snippet") },
    { key: "agent", label: t("setting.agent") },
    { key: "plugin", label: t("plugin.title") },
    { key: "security", label: t("setting.security") },
    { key: "license", label: t("setting.license") },
  ];

  return (
    <Box sx={{ display: 'flex', height: '100%' }}>

      {/** 左サイドナビ */}
      <List disablePadding sx={{
        width: 120,
        flexShrink: 0,
        borderRight: '1px solid var(--border-primary)',
        backgroundColor: 'var(--bg-dialog)',
        pt: 1,
      }}>
        {menuItems.map((item) => (
          <ListItemButton
            key={item.key}
            selected={activeSection === item.key}
            onClick={() => setActiveSection(item.key)}
            sx={{
              py: 1,
              px: 1.5,
              fontSize: '13px',
              '&.Mui-selected': {
                backgroundColor: 'var(--selected-menu)',
                color: 'var(--selected-text)',
              },
              '&.Mui-selected:hover': {
                backgroundColor: 'var(--selected-menu)',
              },
              '&:hover': {
                backgroundColor: 'var(--bg-elevated)',
              },
            }}
          >
            <ListItemText
              primary={item.label}
              primaryTypographyProps={{ fontSize: '13px' }}
            />
          </ListItemButton>
        ))}
      </List>

      {/** 右コンテンツ */}
      <Box sx={{ flex: 1, minWidth: 0, overflowY: 'auto' }}>

        {activeSection === "basic" && (
          <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', overflow: 'hidden' }}>
            {/** 設定部分のみスクロールさせ、保存ボタンは常に見える位置に固定する */}
            <div className="formGrid" style={{ padding: '20px 24px', flex: 1, minHeight: 0, overflowY: 'auto' }}>
              <div className="formContainer">
                {/** 言語選択 */}
                <FormControl>
                  <FormLabel>{t("setting.language")}</FormLabel>
                  <Select
                    value={langList.length > 0 ? i18n.language : ''}
                    onChange={handleLanguageChange}
                    size="small"
                    sx={{
                      fontSize: '13px',
                      color: 'var(--text-primary)',
                      backgroundColor: 'var(--bg-dropdown)',
                      '& .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-input)' },
                      '&:hover .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-strong)' },
                      '& .MuiSvgIcon-root': { color: 'var(--text-muted)' },
                    }}
                    MenuProps={{ PaperProps: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)' } } }}
                  >
                    {langList.map((lang) => (
                      <MenuItem key={lang.code} value={lang.code} sx={{ fontSize: '13px' }}>{lang.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
                {/** テーマ選択 */}
                <FormControl>
                  <FormLabel>{t("setting.theme")}</FormLabel>
                  <Select
                    value={themeList.length > 0 ? theme : ''}
                    onChange={handleThemeChange}
                    size="small"
                    sx={{
                      fontSize: '13px',
                      color: 'var(--text-primary)',
                      backgroundColor: 'var(--bg-dropdown)',
                      '& .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-input)' },
                      '&:hover .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-strong)' },
                      '& .MuiSvgIcon-root': { color: 'var(--text-muted)' },
                    }}
                    MenuProps={{ PaperProps: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)' } } }}
                  >
                    {themeList.map((t) => (
                      <MenuItem key={t.id} value={t.id} sx={{ fontSize: '13px' }}>{t.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
                {/** デフォルトパス保存先 */}
                <FormControl>
                  <FormLabel>{t("setting.defaultPath")}</FormLabel>
                  <TextField
                    size="small"
                    value={pathDefault}
                    onClick={handleSelectDefaultPath}
                    InputProps={{
                      readOnly: true,
                      startAdornment: (
                        <InputAdornment position="start">
                          <FolderIcon sx={{ color: 'var(--text-muted)', fontSize: '20px' }} />
                        </InputAdornment>
                      ),
                    }}
                    sx={{ cursor: 'pointer', '& input': { cursor: 'pointer' } }}
                  />
                </FormControl>
                {/** 起動時の動作 */}
                <Paper variant="outlined" sx={{
                  p: 2,
                  backgroundColor: 'var(--bg-overlay)',
                  borderColor: 'var(--border-primary)',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 1,
                }}>
                  <Box sx={{ display: 'flex', flexDirection: 'row', gap: 3 }}>
                    <FormControlLabel
                      control={
                        <Switch checked={pathRunWith} onChange={(e) => handleSwitch(e, setPathRunWith)} size="small" />
                      }
                      label={t("setting.runWithOpen")}
                      sx={{ '& .MuiFormControlLabel-label': { fontSize: '13px', color: 'var(--text-primary)' } }}
                    />
                    <FormControlLabel
                      control={
                        <Switch checked={pathOpenWith} disabled={!pathRunWith} onChange={(e) => handleSwitch(e, setPathOpenWith)} size="small" />
                      }
                      label={t("setting.openWithNote")}
                      sx={{
                        '& .MuiFormControlLabel-label': {
                          fontSize: '13px',
                          color: pathRunWith ? 'var(--text-primary)' : 'var(--text-disabled)',
                        },
                      }}
                    />
                  </Box>
                  <Box sx={{ display: 'flex', flexDirection: 'row', gap: 2, alignItems: 'center' }}>
                    <FormLabel sx={{ fontSize: '13px', whiteSpace: 'nowrap', m: 0 }}>{t("setting.treeDisplayMode")}</FormLabel>
                    <Select
                      value={treeDisplayMode}
                      onChange={handleTreeDisplayModeChange}
                      size="small"
                      sx={{
                        fontSize: '13px',
                        minWidth: 120,
                        color: 'var(--text-primary)',
                        backgroundColor: 'var(--bg-dropdown)',
                        '& .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-input)' },
                        '&:hover .MuiOutlinedInput-notchedOutline': { borderColor: 'var(--border-strong)' },
                        '& .MuiSvgIcon-root': { color: 'var(--text-muted)' },
                      }}
                      MenuProps={{ PaperProps: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)' } } }}
                    >
                      <MenuItem value="none" sx={{ fontSize: '13px' }}>{t("setting.treeDisplayMode_none")}</MenuItem>
                      <MenuItem value="commit" sx={{ fontSize: '13px' }}>{t("setting.treeDisplayMode_commit")}</MenuItem>
                      <MenuItem value="publish" sx={{ fontSize: '13px' }}>{t("setting.treeDisplayMode_publish")}</MenuItem>
                    </Select>
                    <FormControlLabel
                      control={
                        <Switch checked={treeExpandTargets} disabled={treeDisplayMode === 'none'} onChange={handleTreeExpandTargetsChange} size="small" />
                      }
                      label={t("setting.treeExpandTargets")}
                      sx={{
                        ml: 0,
                        '& .MuiFormControlLabel-label': {
                          fontSize: '13px',
                          color: treeDisplayMode !== 'none' ? 'var(--text-primary)' : 'var(--text-disabled)',
                        },
                      }}
                    />
                  </Box>
                  {/** プレビュー画面のスクロールバー */}
                  <FormControlLabel
                    control={
                      <Switch checked={previewScrollbar} onChange={handlePreviewScrollbarChange} size="small" />
                    }
                    label={t("setting.previewScrollbar")}
                    sx={{ ml: 0, '& .MuiFormControlLabel-label': { fontSize: '13px', color: 'var(--text-primary)' } }}
                  />
                </Paper>

                {/** 自動保存 */}
                <Paper variant="outlined" sx={{
                  p: 2,
                  backgroundColor: 'var(--bg-overlay)',
                  borderColor: 'var(--border-primary)',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 1,
                }}>
                  <Box sx={{ display: 'flex', flexDirection: 'row', gap: 2, alignItems: 'center', flexWrap: 'wrap' }}>
                    <FormControlLabel
                      control={
                        <Switch checked={autoSaveEnabled} onChange={(e) => setAutoSaveEnabled(e.target.checked)} size="small" />
                      }
                      label={t("setting.autoSave")}
                      sx={{ ml: 0, '& .MuiFormControlLabel-label': { fontSize: '13px', color: 'var(--text-primary)' } }}
                    />
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                      <FormLabel sx={{ fontSize: '13px', whiteSpace: 'nowrap', m: 0, color: autoSaveEnabled ? 'var(--text-primary)' : 'var(--text-disabled)' }}>
                        {t("setting.autoSaveInterval")}
                      </FormLabel>
                      <TextField
                        type="number"
                        size="small"
                        value={autoSaveInterval}
                        disabled={!autoSaveEnabled}
                        onChange={(e) => setAutoSaveInterval(Math.max(1, parseInt(e.target.value, 10) || 1))}
                        inputProps={{ min: 1, style: { width: 56, textAlign: 'right' } }}
                      />
                      <FormLabel sx={{ fontSize: '13px', m: 0, color: autoSaveEnabled ? 'var(--text-primary)' : 'var(--text-disabled)' }}>
                        {t("setting.autoSaveMinutes")}
                      </FormLabel>
                    </Box>
                    <FormControlLabel
                      control={
                        <Switch checked={autoSaveOnClose} onChange={(e) => setAutoSaveOnClose(e.target.checked)} size="small" />
                      }
                      label={t("setting.autoSaveOnClose")}
                      sx={{ ml: 0, '& .MuiFormControlLabel-label': { fontSize: '13px', color: 'var(--text-primary)' } }}
                    />
                    <FormControlLabel
                      control={
                        <Switch checked={autoSaveOnLeave} onChange={(e) => setAutoSaveOnLeave(e.target.checked)} size="small" />
                      }
                      label={t("setting.autoSaveOnLeave")}
                      sx={{ ml: 0, '& .MuiFormControlLabel-label': { fontSize: '13px', color: 'var(--text-primary)' } }}
                    />
                  </Box>
                  {/* 確認は終了保存/一覧保存の補足。どちらかがONの時だけ設定できる */}
                  <FormControlLabel
                    control={
                      <Switch checked={autoSaveConfirm && (autoSaveOnClose || autoSaveOnLeave)} disabled={!(autoSaveOnClose || autoSaveOnLeave)} onChange={(e) => setAutoSaveConfirm(e.target.checked)} size="small" />
                    }
                    label={t("setting.autoSaveConfirm")}
                    sx={{ ml: 0, '& .MuiFormControlLabel-label': { fontSize: '13px', color: (autoSaveOnClose || autoSaveOnLeave) ? 'var(--text-primary)' : 'var(--text-disabled)' } }}
                  />
                  <FormLabel sx={{ fontSize: '12px', color: 'var(--text-muted)', m: 0 }}>
                    {t("setting.autoSaveHint")}
                  </FormLabel>
                </Paper>

                {/** 新規バインダーの既定値（Git）。頻繁に触る設定ではないため折りたたむ */}
                <Accordion
                  expanded={binderDefaultsOpen}
                  onChange={(_, expanded) => setBinderDefaultsOpen(expanded)}
                  disableGutters
                  sx={{
                    backgroundColor: 'transparent',
                    boxShadow: 'none',
                    border: '1px solid var(--border-primary)',
                    '&::before': { display: 'none' },
                  }}
                >
                  <AccordionSummary expandIcon={<ExpandMoreIcon sx={{ color: 'var(--text-secondary)' }} />}>
                    <Typography sx={{ fontSize: '13px', color: 'var(--text-secondary)' }}>
                      {t("setting.binderDefaults")}
                    </Typography>
                  </AccordionSummary>
                  <AccordionDetails sx={{ display: 'flex', flexDirection: 'column', gap: 1.5, pt: 0 }}>
                    <FormLabel sx={{ fontSize: '12px', color: 'var(--text-muted)', m: 0 }}>
                      {t("setting.binderDefaultsHint")}
                    </FormLabel>
                    {/** デフォルトのブランチ名 */}
                    <FormControl>
                      <FormLabel>{t("setting.defaultBranch")}</FormLabel>
                      <TextField size="small" value={gitBranch} onChange={(e) => setGitBranch(e.target.value)} />
                    </FormControl>
                    {/** 作業ブランチ名 */}
                    <FormControl>
                      <FormLabel>{t("setting.workBranch")}</FormLabel>
                      <TextField size="small" value={gitWorkBranch} onChange={(e) => setGitWorkBranch(e.target.value)} />
                    </FormControl>
                    {/** ユーザ名 */}
                    <FormControl>
                      <FormLabel>{t("setting.gitName")}</FormLabel>
                      <TextField size="small" value={gitName} onChange={(e) => setGitName(e.target.value)} />
                    </FormControl>
                    {/** メールアドレス */}
                    <FormControl>
                      <FormLabel>{t("setting.gitMail")}</FormLabel>
                      <TextField size="small" value={gitMail} onChange={(e) => setGitMail(e.target.value)} />
                    </FormControl>
                  </AccordionDetails>
                </Accordion>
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
        )}

        {activeSection === "editor" && (
          <EditorSetting />
        )}

        {activeSection === "snippet" && (
          <SnippetSetting />
        )}

        {activeSection === "agent" && (
          <AgentSetting />
        )}

        {activeSection === "security" && (
          <div className="formGrid" style={{ margin: '20px 24px', padding: '8px' }}>
            <FormControl>
              <FormLabel>{t("setting.allowedCDNs")}</FormLabel>
              <p style={{ fontSize: '12px', color: 'var(--text-muted)', margin: '0 0 8px 0' }}>
                {t("setting.allowedCDNsHint")}
              </p>
              <List dense disablePadding>
                {allowedCDNs.map((domain) => (
                  <ListItemButton
                    key={domain}
                    disableRipple
                    sx={{
                      py: 0.5,
                      cursor: 'default',
                      '&:hover': { backgroundColor: 'var(--bg-elevated)' },
                    }}
                  >
                    <ListItemText
                      primary={domain}
                      primaryTypographyProps={{ fontSize: '13px' }}
                    />
                    <ListItemIcon sx={{ minWidth: 'auto' }}>
                      <IconButton
                        size="small"
                        onClick={() => handleRemoveDomain(domain)}
                        sx={{ '& svg': { fill: 'var(--accent-red)' } }}
                      >
                        <DeleteIcon fontSize="small" />
                      </IconButton>
                    </ListItemIcon>
                  </ListItemButton>
                ))}
              </List>
              <Box sx={{ display: 'flex', gap: 1, mt: 1, alignItems: 'center' }}>
                <TextField
                  size="small"
                  value={newDomain}
                  onChange={(e) => setNewDomain(e.target.value)}
                  placeholder={t("setting.domainPlaceholder")}
                  onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); handleAddDomain(); } }}
                  sx={{ flex: 1 }}
                />
                <ActionButton variant="save" label={t("common.add")} icon={<AddIcon />} onClick={handleAddDomain} disabled={!newDomain.trim()} size="small" />
              </Box>
            </FormControl>
          </div>
        )}

        {activeSection === "plugin" && (
          <AppPluginSetting />
        )}

        {activeSection === "license" && (
          <LicenseSetting />
        )}

      </Box>

    </Box>
  );
}
export default Setting;
