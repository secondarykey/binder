import { describe, it, expect } from 'vitest';
import { measureOverflow } from '../components/editor/toolbar-overflow';

// 右端を決めた要素を作る（jsdom は配置を計算しないので getBoundingClientRect を差し替える）。key が無ければ区切り線
function el(right, key) {
  const e = document.createElement(key === undefined ? 'span' : 'button');
  if (key !== undefined) e.dataset.overflowKey = key;
  e.getBoundingClientRect = () => ({ left: right - 20, right });
  return e;
}

function bar(right, children) {
  const b = document.createElement('div');
  b.getBoundingClientRect = () => ({ left: 0, right });
  children.forEach((c) => b.appendChild(c));
  return b;
}

describe('measureOverflow', () => {
  it('全部収まれば何も隠さない（「»」の分は空けない）', () => {
    const items = [el(30, 'a'), el(90, 'b'), el(100.4, 'c')];
    expect(measureOverflow(bar(100, items), 34)).toEqual({ keys: [], left: 100.4 + 2 });
    expect(items.map((i) => i.style.visibility)).toEqual(['', '', '']);
  });

  it('はみ出すときは「»」の分を空けて隠し、隠したものの key と「»」の位置を返す', () => {
    const items = [el(30, 'a'), el(60, 'b'), el(70), el(90, 'c'), el(120, 'd'), el(130), el(160, 'e')];
    // 100 - 34 = 66 を越えるものを隠す
    expect(measureOverflow(bar(100, items), 34)).toEqual({ keys: ['c', 'd', 'e'], left: 62 });
    expect(items.map((i) => i.style.visibility)).toEqual(['', '', 'hidden', 'hidden', 'hidden', 'hidden', 'hidden']);
  });

  it('見えている最後が区切り線なら、それも隠す', () => {
    const items = [el(30, 'a'), el(40), el(90, 'b')];
    expect(measureOverflow(bar(80, items), 34)).toEqual({ keys: ['b'], left: 32 });
    expect(items[1].style.visibility).toBe('hidden');
  });

  it('「»」自身は数えない', () => {
    const btn = el(500);
    btn.dataset.overflowButton = '';
    const items = [el(30, 'a'), btn];
    expect(measureOverflow(bar(100, items), 34)).toEqual({ keys: [], left: 32 });
    expect(btn.style.visibility).toBe('');
  });

  it('広がったら隠していたものを戻す', () => {
    const items = [el(30, 'a'), el(160, 'b')];
    const b = bar(100, items);
    expect(measureOverflow(b, 34).keys).toEqual(['b']);
    b.getBoundingClientRect = () => ({ left: 0, right: 200 });
    expect(measureOverflow(b, 34).keys).toEqual([]);
    expect(items[1].style.visibility).toBe('');
  });
});
