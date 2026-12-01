import { useEffect, useState, useContext } from "react";
import { Events } from '@wailsio/runtime';

import { Box, FormControl, FormLabel, MenuItem, Select, Tooltip } from "@mui/material";
import InfoOutlinedIcon from '@mui/icons-material/InfoOutlined';
import CheckIcon from '@mui/icons-material/Check';

import { GetAgents, GetBinderAgentID, SaveBinderAgentID } from "../../bindings/binder/api/app";
import { EventContext } from "../Event";
import { useDialogMessage } from './components/DialogError';
import { ActionButton } from './components/ActionButton';
import { agentLabel, defaultAgentIndex } from '../agentName';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * バインダー設定の「AI アシスタント」。アプリ設定で足したもののうち、このバインダーで使うものを選ぶ。
 * 選ばなければ既定のもの（アプリ設定で星を付けたもの）。
 * 保存先はアプリの設定（setting.json の binderAgents。バインダーの絶対パスがキー）なので、読み取り専用で開いていても保存できる。
 */
function BinderAgentSetting() {

  const evt = useContext(EventContext);
  const { showError } = useDialogMessage();
  const { t } = useTranslation();

  const [agents, setAgents] = useState([]);
  // 選んでいるエージェントの ID。空は既定
  const [agentId, setAgentId] = useState("");

  useEffect(() => {
    Promise.all([GetAgents(), GetBinderAgentID()]).then(([list, id]) => {
      const l = list || [];
      setAgents(l);
      // 一覧から消えたものを選んでいたら既定と同じに見せる（Go も既定で起動する）
      setAgentId(l.some((a) => a.id === id) ? id : "");
    }).catch((err) => showError(err));
  }, []);

  const handleSave = () => {
    SaveBinderAgentID(agentId).then(() => {
      evt.showSuccessMessage(t("common.updated"));
      // 左メニューの頼むボタンと会話のウィンドウの名前を出し直す
      Events.Emit('binder:agent:changed');
    }).catch((err) => showError(err));
  };

  const def = agents[defaultAgentIndex(agents)];

  return (
    <div className="formGrid" style={{ margin: '20px 24px', padding: '8px' }}>

      <FormControl>
        <FormLabel sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          {t("binder.agentSelect")}
          <Tooltip title={t("binder.agentSelectHint")} placement="right">
            <InfoOutlinedIcon sx={{ fontSize: '16px', color: 'var(--text-muted)' }} />
          </Tooltip>
        </FormLabel>
        <Select size="small" value={agentId} onChange={(e) => setAgentId(e.target.value)} displayEmpty
          inputProps={{ 'aria-label': t("binder.agentSelect") }}
          MenuProps={{ PaperProps: { sx: { backgroundColor: 'var(--bg-dropdown)', color: 'var(--text-primary)' } } }}>
          <MenuItem value="">{t("binder.agentDefault", { name: def ? agentLabel(def, t) : "" })}</MenuItem>
          {agents.map((a) => (
            <MenuItem key={a.id} value={a.id}>{agentLabel(a, t)}</MenuItem>
          ))}
        </Select>
      </FormControl>

      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <ActionButton variant="save" label={t("common.save")} icon={<CheckIcon style={{ filter: 'drop-shadow(2px 2px 2px currentColor)' }} />} onClick={handleSave} />
      </Box>

    </div>
  );
}

export default BinderAgentSetting;
