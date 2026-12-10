import { describe, it, expect } from 'vitest';
import { measureOverflow } from '../components/editor/toolbar-overflow';

// 右端を決めた要素を作る（jsdom は配置を計算しないので getBoundingClientRect を差し替える）
function el(right, key) {
  const e = document.createElement(key === undefined ? 'span' : 'button');
  if (key !== undefined) e.dataset.overflowKey = key;
  e.getBoundingClientRect = () => ({ right });
  return e;
}

function bar(right, children) {
  const b = document.createElement('div');
  b.getBoundingClientRect = () => ({ right });
  children.forEach((c) => b.appendChild(c));
  return b;
}

describe('measureOverflow', () => {
  it('右端を越えたものを隠し、印のあるものの key を並びの順で返す', () => {
    const items = [el(30, 'a'), el(60, 'b'), el(70), el(100.4, 'c'), el(120, 'd'), el(130), el(160, 'e')];
    const b = bar(100, items);
    expect(measureOverflow(b)).toEqual(['d', 'e']);
    // 区切り線（key 無し）も隠す。小数の誤差は見逃す
    expect(items.map((i) => i.style.visibility)).toEqual(['', '', '', '', 'hidden', 'hidden', 'hidden']);
  });

  it('広がったら隠していたものを戻す', () => {
    const items = [el(30, 'a'), el(160, 'b')];
    const b = bar(100, items);
    expect(measureOverflow(b)).toEqual(['b']);
    b.getBoundingClientRect = () => ({ right: 200 });
    expect(measureOverflow(b)).toEqual([]);
    expect(items[1].style.visibility).toBe('');
  });
});
