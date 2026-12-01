import { useState, useContext } from "react";
import { Grid, TextField, FormControl, FormLabel, LinearProgress, Typography } from "@mui/material";
import PublishedWithChangesIcon from "@mui/icons-material/PublishedWithChanges";

import Event, { EventContext, useEventListener } from '../Event';
import { ActionButton } from './components/ActionButton';
import { progressView } from '../publish-progress';
import "../language";
import { useTranslation } from 'react-i18next';

/**
 * Generateフォーム（PublishModalの右パネル）
 * CommitのCommit.jsx と同じ構造で、
 * PublishComment イベントでコメントを受け取り、
 * Generate ボタン押下で PublishGenerate イベントを発火する。
 */
function GenerateForm({ date, template }) {

  const evt = useContext(EventContext);
  const {t} = useTranslation();
  const [comment, setComment] = useState("Generate:");
  const [progress, setProgress] = useState({ running: false, current: 0, total: 0 });

  useEventListener(Event.PublishComment, (c) => {
    setComment(c);
  });
  useEventListener(Event.PublishProgress, (p) => {
    setProgress(p);
  });

  const handleGenerate = () => {
    evt.raise(Event.PublishGenerate, comment);
  };

  const rowNum = Math.min(comment.split("\n").length + 1, 10);

  return (
    <Grid className="formGrid">

      {template && (
        <Typography variant="body2" sx={{ mx: 1, mb: 1, color: 'var(--text-secondary)' }}>
          {t("template.batchPublishNotice")}
        </Typography>
      )}

      <FormControl>
        <FormLabel>{t("publishModal.generateComment")}</FormLabel>
        <TextField
          multiline={true}
          rows={rowNum}
          value={comment}
          style={{ minWidth: "500px" }}
          onChange={(e) => setComment(e.target.value)}
        />
      </FormControl>

      {progress.running && (() => {
        const view = progressView(progress);
        return (
          <div style={{ margin: "0 8px" }}>
            <LinearProgress
              variant={view.value === null ? "indeterminate" : "determinate"}
              value={view.value ?? undefined}
            />
            <Typography variant="caption" sx={{ display: 'block', mt: 0.5, color: 'var(--text-secondary)' }}>
              {t(view.label, view.params)}
            </Typography>
          </div>
        );
      })()}

      <FormControl style={{ display: "flex", flexFlow: "row", margin: "10px", justifyContent: "flex-end" }}>
        <ActionButton variant="confirm" label={t("publishModal.generate")} icon={<PublishedWithChangesIcon />} onClick={handleGenerate} disabled={progress.running} />
      </FormControl>

    </Grid>
  );
}

export default GenerateForm;
