import { describe, it, expect } from 'vitest';
import { isInsideQuote } from '@shared/editor/template-detect';

describe('isInsideQuote', () => {
  const text = '{{ link "aaaa" }}';
  const at = (s) => text.indexOf(s) + s.length;

  it('開き引用符の直後と文字列の中は true', () => {
    expect(isInsideQuote(text, at('link "'))).toBe(true);
    expect(isInsideQuote(text, at('"aa'))).toBe(true);
  });

  it('閉じ引用符の直後（後ろの空白を消したところ）は false', () => {
    expect(isInsideQuote(text, at('"aaaa"'))).toBe(false);
    expect(isInsideQuote('{{ link "aaaa"', 14)).toBe(false);
  });

  it('{{ }} の外・閉じたあとは false', () => {
    expect(isInsideQuote('"aaaa', 3)).toBe(false);
    expect(isInsideQuote('{{ link "a" }} "b', 17)).toBe(false);
  });

  it('2 つめの引数の引用符の中は true、エスケープした引用符では閉じない', () => {
    expect(isInsideQuote('{{ f "a" "b', 11)).toBe(true);
    expect(isInsideQuote('{{ f "a\\"b', 10)).toBe(true);
  });

  it('バッククォートの中の " は引用符にしない', () => {
    expect(isInsideQuote('{{ f `a"b', 9)).toBe(false);
  });
});
