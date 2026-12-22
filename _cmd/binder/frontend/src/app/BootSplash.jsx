import { CircularProgress } from '@mui/material';

import '../assets/BootSplash.css';

/**
 * 起動してから、前回のバインダー（または履歴一覧）が出るまでの画面。
 * すぐ開けるときに点滅しないよう、中身は少し待ってから出す（BootSplash.css）
 * @param {{ dir: string }} props 開いているバインダーのディレクトリ（決まる前は空）
 */
function BootSplash({ dir }) {
  const name = dir ? dir.split(/[\\/]/).filter(Boolean).pop() : "";
  return (
    <div id="bootSplash" aria-busy="true">
      {name && (
        <div className="bootSplashContent">
          <CircularProgress size={28} color="inherit" />
          <span>{name}</span>
        </div>
      )}
    </div>
  );
}

export default BootSplash;
