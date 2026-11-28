import { useState, useEffect, useRef, useCallback } from 'react';
import { stepZoom, wheelPixels, createWheelStepper, isZoomModifier, isZoomResetKey } from './view-zoom';

/**
 * ペイン（エディタ・プレビュー）の表示倍率を持つフック。
 *
 * 返した ref を付けた要素の中で Ctrl+ホイール（macOS は ⌘ / ピンチ）を回すと倍率が変わり、
 * Ctrl+0 で 100% に戻る。倍率は保存しない。
 * iframe の中の操作は親まで届かないので、HTMLFrame には wheel / reset を渡す。
 *
 * 中の部品が先に処理したホイール（図の拡大など。defaultPrevented）は使わない。
 *
 * @param {object} [options]
 * @param {boolean} [options.enabled=true] false の間はホイール・キーを拾わない
 *   （Binder のダイアグラムの表示のように、ホイールを自分で使う中身のとき）
 * @returns {{ ref, zoom, shown, zoomIn, zoomOut, reset, wheel }}
 *   shown は倍率を操作するたびに増える数（ZoomIndicator の表示のきっかけ）
 */
export function useViewZoom({ enabled = true } = {}) {
  const [zoom, setZoom] = useState(1);
  const [shown, setShown] = useState(0);
  const [el, setEl] = useState(null);
  const stepperRef = useRef(null);
  if (!stepperRef.current) stepperRef.current = createWheelStepper();
  const enabledRef = useRef(enabled);
  enabledRef.current = enabled;

  const change = useCallback((fn) => {
    setZoom(fn);
    setShown((n) => n + 1);
  }, []);

  const zoomIn = useCallback(() => change((z) => stepZoom(z, 1)), [change]);
  const zoomOut = useCallback(() => change((z) => stepZoom(z, -1)), [change]);
  const reset = useCallback(() => change(() => 1), [change]);

  // ホイール 1 回ぶん。溜まって 1 段に達したら動かす
  const wheel = useCallback((e) => {
    const dir = stepperRef.current(wheelPixels(e));
    if (dir) change((z) => stepZoom(z, dir));
  }, [change]);

  useEffect(() => {
    if (!el) return undefined;
    const onWheel = (e) => {
      if (!enabledRef.current || !isZoomModifier(e) || e.defaultPrevented) return;
      e.preventDefault();
      wheel(e);
    };
    const onKeyDown = (e) => {
      if (!enabledRef.current || !isZoomResetKey(e)) return;
      e.preventDefault();
      reset();
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    el.addEventListener('keydown', onKeyDown);
    return () => {
      el.removeEventListener('wheel', onWheel);
      el.removeEventListener('keydown', onKeyDown);
    };
  }, [el, wheel, reset]);

  return { ref: setEl, zoom, shown, zoomIn, zoomOut, reset, wheel };
}

export default useViewZoom;
