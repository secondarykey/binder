import { useLayoutEffect, useRef, useState } from "react";

/**
 * ツールバーの幅に収まらなかったボタンを調べる。
 *
 * bar の直下の要素のうち、右端が bar の右端を越えたものを visibility: hidden にする
 * （半分だけ見えて押せる状態にしない。場所は残すので、隠しても並びは変わらず測り直しが揺れない）。
 * 隠したもののうち data-overflow-key を持つものの key を、並びの順で返す。
 * 区切り線のように key の無いものは隠すだけ。
 *
 * @param {HTMLElement} bar
 * @returns {string[]}
 */
export function measureOverflow(bar) {
  const right = bar.getBoundingClientRect().right;
  const keys = [];
  for (const el of bar.children) {
    // 小数の誤差で端のボタンを隠さないよう、少しだけ余裕を見る
    const over = el.getBoundingClientRect().right > right + 0.5;
    el.style.visibility = over ? "hidden" : "";
    const key = el.dataset.overflowKey;
    if (over && key) keys.push(key);
  }
  return keys;
}

const sameKeys = (a, b) => a.length === b.length && a.every((k, i) => k === b[i]);

/**
 * ツールバーの幅に収まらず隠れたボタンの key を持つ。
 * 返す ref を、はみ出したら切れる（overflow: hidden）ボタンの並びに付ける。
 * 幅が変わったとき（ResizeObserver）と、描き直したとき（ボタンの数が変わる）に測り直す。
 *
 * @returns {{ ref: import("react").RefObject<HTMLElement>, hidden: string[] }}
 */
export function useToolbarOverflow() {
  const ref = useRef(null);
  const [hidden, setHidden] = useState([]);

  // 依存を付けない: 出すボタンは props で変わるので、描き直すたびに測る（ツールバーは memo なので描き直しは少ない）
  useLayoutEffect(() => {
    const bar = ref.current;
    if (!bar) return undefined;
    const update = () => {
      const keys = measureOverflow(bar);
      setHidden((prev) => (sameKeys(prev, keys) ? prev : keys));
    };
    update();
    const ro = new ResizeObserver(update);
    ro.observe(bar);
    return () => ro.disconnect();
  });

  return { ref, hidden };
}
