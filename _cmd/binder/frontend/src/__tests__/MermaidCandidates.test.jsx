import { describe, it, expect } from 'vitest';
import { mermaidKnownKeywords, buildMermaidCandidates } from '@shared/editor/mermaid-candidates';
import ja from '../../../../../setup/defaults/_assets/languages/ja.json';
import en from '../../../../../setup/defaults/_assets/languages/en.json';

// "autocomplete.mermaid.venn" のような ID で言語ファイルを引く（無ければ undefined）
function lookup(lang, id) {
  return id.split('.').reduce((o, k) => (o == null ? undefined : o[k]), lang);
}

describe('mermaid の図の種類の補完候補', () => {
  // 翻訳関数は ID をそのまま返す。ラベルが ID のままなら対応表に無い
  const candidates = buildMermaidCandidates(mermaidKnownKeywords, (id) => id);

  it('既知のキーワードはすべて翻訳の ID を持ち、日本語と英語の両方にある', () => {
    for (const c of candidates) {
      expect(c.detail, c.label).toMatch(/^autocomplete\.mermaid\./);
      expect(lookup(ja, c.detail), `ja: ${c.detail}`).toEqual(expect.any(String));
      expect(lookup(en, c.detail), `en: ${c.detail}`).toEqual(expect.any(String));
    }
  });

  it('mermaid 12 で書けるキーワードで venn・swimlane・railroad を持つ', () => {
    // 12 では -beta 無しの venn / swimlane / railroad は detectType を通らず、候補から外れる
    expect(mermaidKnownKeywords).toContain('venn-beta');
    expect(mermaidKnownKeywords).not.toContain('venn');
    expect(mermaidKnownKeywords).toContain('swimlane-beta');
    for (const k of ['railroad-beta', 'railroad-ebnf-beta', 'railroad-abnf-beta', 'railroad-peg-beta']) {
      expect(mermaidKnownKeywords).toContain(k);
    }
  });

  it('mermaid 13 の -beta 無しの名前にもラベルが付く', () => {
    const labels = buildMermaidCandidates(['venn', 'swimlane', 'railroad'], (id) => lookup(ja, id) ?? id);
    expect(labels.map(c => c.detail)).toEqual(['ベン図', 'スイムレーン図', '鉄道図（中間表現）']);
  });

  it('-beta を外した名前・13 で増えた図・flowchart-elk も日本語と英語の両方にある', () => {
    const names = ['xychart', 'sankey', 'block', 'packet', 'architecture', 'radar', 'treemap', 'treeView', 'wardley', 'venn', 'cynefin',
      'swimlane', 'railroad-ebnf', 'railroad-abnf', 'railroad-peg', 'railroad', 'usecase', 'agentflow', 'json', 'yaml', 'c4-beta', 'flowchart-elk'];
    for (const c of buildMermaidCandidates(names, (id) => id)) {
      expect(c.detail, c.label).toMatch(/^autocomplete\.mermaid\./);
      expect(lookup(ja, c.detail), `ja: ${c.detail}`).toEqual(expect.any(String));
      expect(lookup(en, c.detail), `en: ${c.detail}`).toEqual(expect.any(String));
    }
  });
});
