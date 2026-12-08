import { describe, it, expect } from 'vitest';
import { toggleBulletList } from '../components/editor/bullet-list';

// 置き換えた後の本文と選択範囲（| で選択の始まりと終わりを表す）
function apply(value, start, end = start) {
  const r = toggleBulletList(value, start, end);
  if (!r) return null;
  const text = value.substring(0, r.start) + r.text + value.substring(r.end);
  if (r.selectionStart === r.selectionEnd) {
    return text.substring(0, r.selectionStart) + '|' + text.substring(r.selectionStart);
  }
  return text.substring(0, r.selectionStart) + '|' + text.substring(r.selectionStart, r.selectionEnd) + '|' + text.substring(r.selectionEnd);
}

describe('toggleBulletList', () => {
  it('選んでいなければカーソルの行の頭に付け、カーソルは同じ文字の前に残す', () => {
    expect(apply('a\nbcd\ne', 4)).toBe('a\n- bc|d\ne');
  });

  it('空の行なら「- 」を付けてその後ろにカーソルを置く', () => {
    expect(apply('a\n\nb', 2)).toBe('a\n- |\nb');
    expect(apply('', 0)).toBe('- |');
  });

  it('選んだ行すべてに付け、行の途中から選んでも行ごと扱う', () => {
    expect(apply('one\ntwo\nthree', 1, 9)).toBe('- o|ne\n- two\n- t|hree');
  });

  it('空の行は飛ばす', () => {
    expect(apply('one\n\ntwo', 0, 8)).toBe('|- one\n\n- two|');
  });

  it('選びの終わりが次の行の頭なら、その行は含めない', () => {
    expect(apply('one\ntwo\nthree', 0, 8)).toBe('|- one\n- two\n|three');
  });

  it('字下げの後ろに付ける', () => {
    expect(apply('  one\n\ttwo', 0, 10)).toBe('|  - one\n\t- two|');
  });

  it('すべて箇条書きなら外す', () => {
    expect(apply('- one\n* two\n  + three', 0, 21)).toBe('|one\ntwo\n  three|');
    expect(apply('- abc', 4)).toBe('ab|c');
    // 記号の中にカーソルがあれば、記号のあった位置へ
    expect(apply('- abc', 1)).toBe('|abc');
  });

  it('一部だけ箇条書きなら、まだのものに付ける', () => {
    expect(apply('- one\ntwo', 0, 9)).toBe('|- one\n- two|');
  });

  it('空の行だけを幾つも選んだら何もしない', () => {
    expect(toggleBulletList('a\n\n\nb', 2, 4)).toBeNull();
  });
});
