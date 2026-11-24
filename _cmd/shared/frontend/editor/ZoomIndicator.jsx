import { useState, useEffect, useRef } from 'react';
import { Box, Button, IconButton, Tooltip } from '@mui/material';
import AddIcon from '@mui/icons-material/Add';
import RemoveIcon from '@mui/icons-material/Remove';
import { formatZoom } from './view-zoom';

// 最後に操作してから消えるまで（ms）
export const ZOOM_INDICATOR_DURATION = 3000;

const iconSx = {
  width: 24,
  height: 24,
  color: 'var(--text-primary)',
  borderRadius: '4px',
  '&:hover': { backgroundColor: 'var(--bg-overlay)' },
};

/**
 * 表示倍率を変えたときだけペインの上に出す小さな枠（「110%  −  ＋  リセット」）。
 * 最後の操作から 3 秒で消える。カーソルを乗せている間は消さない。
 *
 * Props:
 *   view   - useViewZoom の戻り値（zoom / shown / zoomIn / zoomOut / reset）
 *   labels - { zoomIn, zoomOut, reset } ボタンの文言（reset はボタンに、他は説明に出す）
 *   top    - 親の上端からの位置（px）。上にツールバーが重なるペインで下げる
 *
 * ボタンを押してもエディタのフォーカスを奪わない（mousedown を止める）。
 * 置き場所は親（position: relative）の上端中央。
 */
function ZoomIndicator({ view, labels = {}, top = 8 }) {
  const { zoom, shown, zoomIn, zoomOut, reset } = view;
  const [visible, setVisible] = useState(false);
  const [hover, setHover] = useState(false);
  const timerRef = useRef(null);

  // 操作のたびに出し直し、3 秒数え直す
  useEffect(() => {
    if (!shown) return;
    setVisible(true);
  }, [shown]);

  useEffect(() => {
    clearTimeout(timerRef.current);
    if (!visible || hover) return undefined;
    timerRef.current = setTimeout(() => setVisible(false), ZOOM_INDICATOR_DURATION);
    return () => clearTimeout(timerRef.current);
  }, [visible, hover, shown]);

  if (!visible) return null;

  const keepFocus = (e) => e.preventDefault();

  return (
    <Box
      className="viewZoomIndicator"
      role="status"
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      onMouseDown={keepFocus}
      sx={{
        position: 'absolute',
        top,
        left: '50%',
        transform: 'translateX(-50%)',
        zIndex: 20,
        display: 'flex',
        alignItems: 'center',
        gap: '4px',
        padding: '4px 6px 4px 12px',
        color: 'var(--text-primary)',
        backgroundColor: 'var(--bg-elevated)',
        border: '1px solid var(--border-primary)',
        borderRadius: '6px',
        boxShadow: '0 2px 8px rgba(0, 0, 0, 0.3)',
        fontSize: '13px',
        userSelect: 'none',
        whiteSpace: 'nowrap',
      }}
    >
      <Box component="span" className="viewZoomValue" sx={{ minWidth: '44px', mr: '4px', fontVariantNumeric: 'tabular-nums' }}>
        {formatZoom(zoom)}
      </Box>
      <Tooltip title={labels.zoomOut || ''} placement="bottom">
        <IconButton size="small" aria-label={labels.zoomOut || 'zoom out'} onClick={zoomOut} sx={iconSx}>
          <RemoveIcon sx={{ fontSize: '16px' }} />
        </IconButton>
      </Tooltip>
      <Tooltip title={labels.zoomIn || ''} placement="bottom">
        <IconButton size="small" aria-label={labels.zoomIn || 'zoom in'} onClick={zoomIn} sx={iconSx}>
          <AddIcon sx={{ fontSize: '16px' }} />
        </IconButton>
      </Tooltip>
      <Button
        size="small"
        variant="outlined"
        onClick={reset}
        sx={{
          ml: '4px',
          minWidth: 0,
          padding: '1px 10px',
          fontSize: '12px',
          textTransform: 'none',
          color: 'var(--text-primary)',
          borderColor: 'var(--border-strong)',
          '&:hover': { borderColor: 'var(--border-strong)', backgroundColor: 'var(--bg-overlay)' },
        }}
      >
        {labels.reset || 'Reset'}
      </Button>
    </Box>
  );
}

export default ZoomIndicator;
