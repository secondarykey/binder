/**
 * エディタ・プレビューの表示倍率（Ctrl+ホイール）。
 *
 * 設定には残さない、その場だけの倍率。刻みは Chrome の拡大縮小に揃える。
 * 画面の部品（useViewZoom / ZoomIndicator）から使う計算だけを置く。
 */

// 倍率の刻み（Chrome と同じ並びのうち 50%〜300%）
export const ZOOM_STEPS = [0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3];

// ホイール 1 刻みとみなす量（px）。マウスは 1 ノッチで 100 前後、
// トラックパッド（macOS のピンチを含む）は小さい値が続けて来るので溜めてから 1 段動かす
const WHEEL_THRESHOLD = 50;
// これより間が空いたら溜めた量を捨てる（ms）
const WHEEL_IDLE = 300;
// deltaMode が行・ページ単位のときの px 換算
const LINE_PX = 40;
const PAGE_PX = 800;

const EPS = 1e-6;

/**
 * 倍率を 1 段動かす。dir が正なら拡大、負なら縮小。端ではそのまま返す。
 * 刻みに無い倍率からでも、次に大きい（小さい）刻みへ動く。
 */
export function stepZoom(zoom, dir) {
  if (dir > 0) {
    return ZOOM_STEPS.find((s) => s > zoom + EPS) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1];
  }
  if (dir < 0) {
    for (let i = ZOOM_STEPS.length - 1; i >= 0; i--) {
      if (ZOOM_STEPS[i] < zoom - EPS) return ZOOM_STEPS[i];
    }
    return ZOOM_STEPS[0];
  }
  return zoom;
}

/** 表示する文字（110%） */
export function formatZoom(zoom) {
  return `${Math.round(zoom * 100)}%`;
}

/**
 * フォントサイズ（px の数値か "14px"）に倍率を掛けた CSS の値を返す。
 * 元の大きさが分からないときは undefined（指定しない）。
 */
export function zoomFontSize(size, zoom) {
  const n = typeof size === 'number' ? size : parseFloat(size);
  if (!Number.isFinite(n) || n <= 0) return undefined;
  return `${Math.round(n * zoom * 100) / 100}px`;
}

/** ホイールの量を px に揃える */
export function wheelPixels(e) {
  const dy = e?.deltaY || 0;
  if (e?.deltaMode === 1) return dy * LINE_PX;
  if (e?.deltaMode === 2) return dy * PAGE_PX;
  return dy;
}

/**
 * ホイールの量を溜め、1 段ぶんに達したら向き（1 = 拡大 / -1 = 縮小）を返す関数を作る。
 * 達していなければ 0。手前へ回す（deltaY が負）と拡大する（Chrome と同じ）。
 */
export function createWheelStepper({ threshold = WHEEL_THRESHOLD, idle = WHEEL_IDLE } = {}) {
  let acc = 0;
  let last = -Infinity;
  return (px, now = Date.now()) => {
    if (now - last > idle) acc = 0;
    last = now;
    acc += px;
    if (Math.abs(acc) < threshold) return 0;
    const dir = acc < 0 ? 1 : -1;
    acc = 0;
    return dir;
  };
}

/** Ctrl（macOS は ⌘）を押しながらの操作か */
export function isZoomModifier(e) {
  return !!(e?.ctrlKey || e?.metaKey);
}

/** Ctrl+0（倍率を 100% に戻す）か */
export function isZoomResetKey(e) {
  return isZoomModifier(e) && !e.altKey && !e.shiftKey && (e.key === '0' || e.code === 'Digit0' || e.code === 'Numpad0');
}
