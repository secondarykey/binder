import { describe, it, expect } from 'vitest';
import { extractMermaidErrorLine } from '../components/editor/preview-run';

// mermaid のエラーから、エディタで印を付ける行を取り出す
describe('extractMermaidErrorLine', () => {
  it('12 の文面（on line N）から行を読む', () => {
    const err = new Error('Parse error on line 2:\n...lowchart LR  A --> -->\n-----------------^\nExpecting ...');
    expect(extractMermaidErrorLine(err)).toBe(2);
  });

  it('13 のエラーは line を使う', () => {
    const err = Object.assign(new Error('Error at line 3, column 9: Expected a node id\n  3 | A --> -->\n    |       ^^^'), {
      line: 3, column: 9, shortMessage: 'Expected a node id',
    });
    expect(extractMermaidErrorLine(err)).toBe(3);
  });

  it('13 の文面（at line N）からも行を読む', () => {
    expect(extractMermaidErrorLine(new Error('Error at line 4, column 1: x'))).toBe(4);
  });

  it('図の種類が分からないときは 1 行目', () => {
    expect(extractMermaidErrorLine(new Error('No diagram type detected matching given configuration for text: foo'))).toBe(1);
  });

  it('行が分からなければ 0', () => {
    expect(extractMermaidErrorLine(new Error('something else'))).toBe(0);
    expect(extractMermaidErrorLine(Object.assign(new Error('x'), { line: 0 }))).toBe(0);
  });
});
