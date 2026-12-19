import { describe, it, expect, beforeAll, beforeEach } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import Marked from '@shared/editor/engines/Marked';
import { ALERT_STYLE_ID } from '@shared/editor/engines/Alerts';
import { ALERT_TYPES } from '@shared/editor/alerts';

/**
 * 本体の GitHub Alerts（engines/Alerts.js）と脚注（engines/Footnotes.js）。
 * 出力は同梱のプラグインと同じ形で、バインダーにプラグインがあればプラグインが勝つ。
 */

const here = path.dirname(fileURLToPath(import.meta.url));
const vendorPath = path.resolve(here, '../../../../shared/frontend/vendor/marked.min.js');
const pluginDir = path.resolve(here, '../../../../../setup/defaults/_assets/plugins/marked');

const bundled = (file) => ({
  name: file.replace(/\.js$/, ''),
  content: fs.readFileSync(path.join(pluginDir, file), 'utf8'),
});
const VENDOR = { version: '18.0.7', major: 18, source: 'vendor' };

// プラグインだけを通したときの出力（本体の拡張なし）
function pluginOnly(file, md) {
  const inst = new globalThis.marked.Marked();
  inst.use((0, eval)(bundled(file).content));
  return inst.parse(md);
}

beforeAll(async () => {
  globalThis.marked = await import(pathToFileURL(vendorPath).href);
});

beforeEach(() => {
  globalThis.marked.marked.setOptions(globalThis.marked.marked.getDefaults());
  Marked._markEngineSwapped();
});

const stripStyle = (html) => html.replace(/<style id="[^"]+">[^<]*<\/style>\n/g, '');

describe('alerts in the core', () => {
  it.each(ALERT_TYPES.map((a) => a.type))('draws > [!%s]', async (type) => {
    const html = await Marked.parse(`> [!${type}]\n> body`);
    expect(html).toContain(`<div class="binder-alert alert-${type.toLowerCase()}">`);
    expect(html).toContain('<p>body</p>');
    expect(html).not.toContain('<blockquote>');
  });

  it('uses English titles and the text after the marker', async () => {
    expect(await Marked.parse('> [!NOTE]\n> a')).toContain('</span> Note</p>');
    expect(await Marked.parse('> [!TIP] Shortcut **keys**\n> a')).toContain('</span> Shortcut <strong>keys</strong></p>');
  });

  it('leaves plain quotes and unknown markers as quotes, without the style', async () => {
    const html = await Marked.parse('> plain\n\n> [!OTHER]\n> x');
    expect(html.match(/<blockquote>/g)).toHaveLength(2);
    expect(html).not.toContain('<style');
  });

  // 出力はプラグインと同じ（プラグイン用に書いた CSS がそのまま効く）
  it('outputs the same HTML as the bundled plugin', async () => {
    const md = '> [!WARNING] 注意\n> first\n>\n> second\n\n> [!CAUTION]\n>\n> x\n\n> quote';
    expect(stripStyle(await Marked.parse(md))).toBe(pluginOnly('github-alerts.js', md));
  });

  it('adds the style once, first, with zero specificity', async () => {
    const html = await Marked.parse('> [!NOTE]\n> a\n\n> [!TIP]\n> b');
    expect(html.match(new RegExp(`<style id="${ALERT_STYLE_ID}">`, 'g'))).toHaveLength(1);
    expect(html.indexOf('<style')).toBe(0);
    expect(html).toContain(':where(.binder-alert)');
    expect(html).toContain('var(--binder-alert-note,');
  });

  // バインダーにプラグインがあればそちらが勝ち、本体の CSS も付けない（今までの見た目のまま）
  it('lets the bundled plugin win and adds no style', async () => {
    const plugin = bundled('github-alerts.js');
    plugin.content = plugin.content.replace("NOTE:      'Note'", "NOTE:      '補足'");
    Marked.applyPlugins([plugin], VENDOR);
    const html = await Marked.parse('> [!NOTE]\n> a');
    expect(html).toContain('</span> 補足</p>');
    expect(html).not.toContain('<style');
  });
});

describe('footnotes in the core', () => {
  const md = 'Go[^go] is fast[^go]. See[^1].\n\n[^go]: https://go.dev **site**\n[^1]: one';

  it('draws references and the list at the end', async () => {
    const html = await Marked.parse(md);
    expect(html).toContain('Go<sup id="fnref-go"><a href="#fn-go">[1]</a></sup>');
    // 2 回目の参照は同じ番号で、id を重ねない
    expect(html).toContain('fast<sup><a href="#fn-go">[1]</a></sup>');
    expect(html).toContain('See<sup id="fnref-1"><a href="#fn-1">[2]</a></sup>');
    expect(html).toMatch(/<hr>\n<ol class="footnotes">\n<li id="fn-go" value="1">/);
    // 説明の Markdown を描く（URL もリンクになる）
    expect(html).toContain('<a href="https://go.dev">https://go.dev</a> <strong>site</strong> <a href="#fnref-go" class="footnote-backref">&#8617;</a></li>');
    expect(html).toContain('<li id="fn-1" value="2">one ');
    expect(html.trimEnd().endsWith('</ol>')).toBe(true);
  });

  it('does not show definitions in place', async () => {
    const html = await Marked.parse(md);
    expect(html).not.toContain('[^go]:');
    expect(html).not.toContain('[^1]:');
  });

  // 説明の無い [^id] は書いたまま（GitHub と同じ）
  it('leaves references without a definition as text', async () => {
    const html = await Marked.parse('a[^x] b');
    expect(html).toBe('<p>a[^x] b</p>\n');
  });

  it('matches ids case-insensitively', async () => {
    const html = await Marked.parse('a[^Go]\n\n[^go]: x');
    expect(html).toContain('<sup id="fnref-go">');
    expect(html).toContain('<li id="fn-go" value="1">x ');
  });

  it('resets between parses', async () => {
    await Marked.parse(md);
    expect(await Marked.parse('plain')).toBe('<p>plain</p>\n');
  });

  it('keeps the source line markers', async () => {
    const html = await Marked.parseWithSourceLines('# h\n\nText[^a]\n\n[^a]: note');
    expect(html).toContain('<!-- binder-line:3 -->');
    expect(html).toContain('<li id="fn-a" value="1">note ');
  });

  // バインダーにプラグインがあればそちらが勝ち、一覧は 1 つだけ（プラグインだけのときと同じ）
  it('lets the bundled plugin win without a second list', async () => {
    Marked.applyPlugins([bundled('footnotes.js')], VENDOR);
    const both = await Marked.parse(md);
    expect(both).toBe(pluginOnly('footnotes.js', md));
    expect(both.match(/<ol class="footnotes">/g)).toHaveLength(1);
    // プラグインは説明を書いたまま出す
    expect(both).toContain('https://go.dev **site**');
  });
});
