import { describe, it, expect, beforeAll } from 'vitest';
import * as markedModule from '@shared/vendor/marked.min.js';

import { createMarkdown, escapeHTML, addCodeCopyButtons, agentCodeText } from '../agentMarkdown';

// 同梱の marked（ES モジュール）をそのまま使う
let render;
beforeAll(() => {
  render = createMarkdown(markedModule);
});

describe('agentMarkdown', () => {
  it('Markdown を HTML にする（見出し・太字・リスト・コード・表）', () => {
    const html = render('## 見出し\n\n**太字**\n\n- a\n- b\n\n`code`\n\n| x | y |\n|---|---|\n| 1 | 2 |');
    expect(html).toContain('<h2');
    expect(html).toContain('<strong>太字</strong>');
    expect(html).toContain('<li>a</li>');
    expect(html).toContain('<code>code</code>');
    expect(html).toContain('<table>');
  });

  it('生の HTML は文字として出す', () => {
    const html = render('前\n\n<script>alert(1)</script>\n\n後 <img src=x onerror=alert(1)>');
    expect(html).not.toContain('<script');
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;script&gt;');
  });

  it('画像は読み込まず、代わりの文字を出す', () => {
    const html = render('![図の説明](https://example.com/a.png)');
    expect(html).not.toContain('<img');
    expect(html).toContain('図の説明');
  });

  it('改行はそのまま改行にする', () => {
    expect(render('1 行目\n2 行目')).toContain('<br>');
  });

  it('escapeHTML', () => {
    expect(escapeHTML(`<a href="x">'&'</a>`)).toBe('&lt;a href=&quot;x&quot;&gt;&#39;&amp;&#39;&lt;/a&gt;');
  });
  it('コードブロックを囲み、右上にコピーのボタンを置く。ボタンからコードの中身だけを取れる', () => {
    const html = createMarkdown(markedModule, 'コピー')('前\n\n```markdown\n# 見出し\n<b>x</b>\n```\n\n後 `inline`');
    const div = document.createElement('div');
    div.innerHTML = html;
    const buttons = div.querySelectorAll('.agentCode > button.agentCodeCopy');
    expect(buttons).toHaveLength(1);
    expect(buttons[0].getAttribute('title')).toBe('コピー');
    expect(agentCodeText(buttons[0])).toBe('# 見出し\n<b>x</b>');
    // インラインのコードには付けない
    expect(div.querySelectorAll('code')).toHaveLength(2);
  });

  it('addCodeCopyButtons はバルーンの文字を escape する', () => {
    expect(addCodeCopyButtons('<pre><code>x</code></pre>', '"<')).toContain('title="&quot;&lt;"');
    expect(agentCodeText(null)).toBe('');
  });
});
