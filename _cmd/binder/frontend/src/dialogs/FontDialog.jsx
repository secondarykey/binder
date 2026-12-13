import { useEffect, useRef, useState } from "react";
import { GetFontNames } from "../../bindings/binder/api/shared/shared";
import SharedFontDialog from "./components/FontDialog";

import "../language";
import { useTranslation } from 'react-i18next';

/**
 * Binder 本体用フォントダイアログ
 * 共有 FontDialog にフォント名リストとラベルを渡す
 */
export default function FontDialog({ show, font, onClose }) {
  const { t } = useTranslation();
  const [fontNames, setFontNames] = useState([]);
  const fetchedRef = useRef(false);

  // 一覧は開いたときに取る（1 回だけ）。エディタは閉じたこのダイアログを最初から置いているので、
  // 置いたときに取ると、開かなくても起動のたびにフォントを全部開くことになる（Go 側は 2 回目から覚えている）
  useEffect(() => {
    if (!show || fetchedRef.current) return;
    fetchedRef.current = true;
    GetFontNames().then((names) => {
      setFontNames(names || []);
    }).catch((err) => {
      fetchedRef.current = false;
      console.error('GetFontNames error:', err);
    });
  }, [show]);

  return (
    <SharedFontDialog
      open={show}
      font={font}
      fontNames={fontNames}
      title={t("font.title")}
      okLabel={t("common.ok")}
      sampleLabel={t("font.sample")}
      labels={{
        name: t("font.name"),
        size: t("font.size"),
        color: t("font.color"),
        backgroundColor: t("font.backgroundColor"),
      }}
      onSave={(f) => onClose(f)}
      onClose={() => onClose()}
    />
  );
}
