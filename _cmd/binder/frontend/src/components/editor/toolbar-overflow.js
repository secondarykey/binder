import { useLayoutEffect, useRef, useState } from "react";

// 隠れたボタンのメニュー（「»」）の幅。はみ出すときは、この分を空けてから隠すものを決める
export const OVERFLOW_BUTTON_WIDTH = 32;
// 最後に見えているボタンと「»」の間
const OVERFLOW_BUTTON_GAP = 2;

/**
 * ツールバーの幅に収まらなかったボタンを調べる。
 *
 * bar の直下の要素（data-overflow-button を持つ「»」は除く）を左から見て、全部が収まればそのまま。
 * 収まらなければ、右端に「»」の分（reserve）を空けて、そこを越えるものを隠す。
 * 見えている最後が区切り線（data-overflow-key の無いもの）なら、それも隠す。
 *
 * 隠すのは visibility: hidden（半分だけ見えて押せる状態にしない。場所は残すので、隠しても並びは変わらず
 * 測り直しが揺れない）。
 *
 * @param {HTMLElement} bar
 * @param {number} [reserve] 「»」に空ける幅
 * @returns {{keys: string[], left: number}} 隠したボタンの data-overflow-key（並びの順）と、
 *   「»」を置く位置（bar の左端から。見えている最後のボタンの右）
 */
export function measureOverflow(bar, reserve = OVERFLOW_BUTTON_WIDTH + OVERFLOW_BUTTON_GAP) {
  const rect = bar.getBoundingClientRect();
  const items = Array.from(bar.children).filter((el) => !("overflowButton" in el.dataset));
  const rights = items.map((el) => el.getBoundingClientRect().right);
  // 小数の誤差で端のボタンを隠さないよう、少しだけ余裕を見る
  const fits = rights.every((r) => r <= rect.right + 0.5);
  const limit = fits ? rect.right : rect.right - reserve;

  // 左から見て、最初に越えたものから後ろは全部隠す
  let last = -1;
  while (last + 1 < rights.length && rights[last + 1] <= limit + 0.5) last++;
  if (!fits) {
    while (last >= 0 && !items[last].dataset.overflowKey) last--;
  }

  const keys = [];
  items.forEach((el, i) => {
    const over = i > last;
    el.style.visibility = over ? "hidden" : "";
    const key = el.dataset.overflowKey;
    if (over && key) keys.push(key);
  });
  const left = last >= 0 ? rights[last] - rect.left + OVERFLOW_BUTTON_GAP : 0;
  return { keys, left };
}

const sameResult = (a, b) =>
  a.left === b.left && a.keys.length === b.keys.length && a.keys.every((k, i) => k === b.keys[i]);

/**
 * ツールバーの幅に収まらず隠れたボタンの key と、「»」を置く位置を持つ。
 * 返す ref を、はみ出したら切れる（overflow: hidden・position: relative）ボタンの並びに付ける。
 * 幅が変わったとき（ResizeObserver）と、描き直したとき（ボタンの数が変わる）に測り直す。
 *
 * @returns {{ ref: import("react").RefObject<HTMLElement>, hidden: string[], left: number }}
 */
export function useToolbarOverflow() {
  const ref = useRef(null);
  const [result, setResult] = useState({ keys: [], left: 0 });

  // 依存を付けない: 出すボタンは props で変わるので、描き直すたびに測る（ツールバーは memo なので描き直しは少ない）
  useLayoutEffect(() => {
    const bar = ref.current;
    if (!bar) return undefined;
    const update = () => {
      const next = measureOverflow(bar);
      setResult((prev) => (sameResult(prev, next) ? prev : next));
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(bar);
    return () => ro.disconnect();
  });

  return { ref, hidden: result.keys, left: result.left };
}
