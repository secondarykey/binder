import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, fireEvent, screen, waitFor } from '@testing-library/react';

vi.mock('../../bindings/binder/api/app', () => ({
  GetBinderTree: vi.fn(() => Promise.resolve({
    data: [
      { id: 'self', name: 'Self', type: 'note', updated: '2026-01-01T00:00:00Z', children: [
        { id: 'child', name: 'Child', type: 'diagram', parentId: 'self', updated: '2026-01-01T00:00:00Z' },
      ] },
      { id: 'other', name: 'Other', type: 'note', updated: '2026-03-01T00:00:00Z' },
    ],
  })),
}));

import EditorToolbar from '../components/editor/EditorToolbar';

function setup(overrides = {}) {
  const props = {
    isNote: true, canDownload: true,
    showLineNumbers: true, onToggleLineNumbers: vi.fn(),
    wordWrap: true, onToggleWordWrap: vi.fn(),
    viewer: true, onToggleViewer: vi.fn(),
    text: '# First\n\nbody\n\n## Second\n', cursorLineRef: { current: 5 }, onJumpToLine: vi.fn(),
    snippets: [{ id: 's1', name: 'Snippet 1', body: 'BODY' }], onInsertSnippet: vi.fn(),
    currentId: 'self', onInsertId: vi.fn(), onError: vi.fn(),
    onInsert: vi.fn(), onBulletList: vi.fn(),
    alertsAvailable: true, onInsertAlert: vi.fn(),
    onTableEdit: vi.fn(),
    onFontDialog: vi.fn(), onRunEditor: vi.fn(), onDownloadRaw: vi.fn(), onDownloadExpanded: vi.fn(),
    ...overrides,
  };
  const utils = render(<EditorToolbar {...props} />);
  return { props, ...utils };
}

const button = (container, label) => container.querySelector(`button[aria-label="${label}"]`);

describe('EditorToolbar', () => {
  beforeEach(() => { document.body.innerHTML = ''; });

  it('書式ボタンは挟む記号を渡す', () => {
    const { props, container } = setup();
    fireEvent.click(button(container, 'bold'));
    expect(props.onInsert).toHaveBeenLastCalledWith('**', '**');
    fireEvent.click(button(container, 'italic'));
    expect(props.onInsert).toHaveBeenLastCalledWith('*', '*');
    fireEvent.click(button(container, 'strike'));
    expect(props.onInsert).toHaveBeenLastCalledWith('~~', '~~');
    fireEvent.click(button(container, 'table-edit'));
    expect(props.onTableEdit).toHaveBeenCalled();
    fireEvent.click(button(container, 'bullet-list'));
    expect(props.onBulletList).toHaveBeenCalled();
  });

  it('ノート以外では書式・アウトライン・囲みを出さない', () => {
    const { container } = setup({ isNote: false });
    expect(button(container, 'bold')).toBeNull();
    expect(button(container, 'bullet-list')).toBeNull();
    expect(button(container, 'outline')).toBeNull();
    expect(button(container, 'alerts')).toBeNull();
    expect(button(container, 'table-edit')).toBeNull();
    // ID 挿入とスニペットは種類を問わず出す
    expect(button(container, 'insert-id')).toBeTruthy();
    expect(button(container, 'snippet')).toBeTruthy();
  });

  it('表示の切り替えは 3 つとも呼び出し側へ返す', () => {
    const { props, container } = setup();
    fireEvent.click(container.querySelector('button[value="lineNumbers"]'));
    fireEvent.click(container.querySelector('button[value="wordWrap"]'));
    fireEvent.click(container.querySelector('button[value="viewer"]'));
    expect(props.onToggleLineNumbers).toHaveBeenCalledTimes(1);
    expect(props.onToggleWordWrap).toHaveBeenCalledTimes(1);
    expect(props.onToggleViewer).toHaveBeenCalledTimes(1);
  });

  it('アウトラインは見出しを並べ、カーソルのある見出しを選び、選んだ行を返す', () => {
    const { props, container } = setup();
    fireEvent.click(button(container, 'outline'));
    const first = screen.getByText('First').closest('li');
    const second = screen.getByText('Second').closest('li');
    // カーソルは 5 行目（Second の行）
    expect(first.classList.contains('Mui-selected')).toBe(false);
    expect(second.classList.contains('Mui-selected')).toBe(true);
    fireEvent.click(second);
    expect(props.onJumpToLine).toHaveBeenCalledWith(5);
  });

  it('スニペットを選ぶと本文を返す', () => {
    const { props, container } = setup();
    fireEvent.click(button(container, 'snippet'));
    fireEvent.click(screen.getByText('Snippet 1'));
    expect(props.onInsertSnippet).toHaveBeenCalledWith('BODY');
  });

  it('スニペットは Ctrl+Shift+O でも開く', () => {
    setup();
    expect(screen.queryByText('Snippet 1')).toBeNull();
    fireEvent.keyDown(document, { key: 'O', ctrlKey: true, shiftKey: true });
    expect(screen.getByText('Snippet 1')).toBeTruthy();
  });

  it('スニペットが無ければボタンを出さない', () => {
    const { container } = setup({ snippets: [] });
    expect(button(container, 'snippet')).toBeNull();
  });

  it('ID 挿入は子を先頭に並べ、自分自身は出さず、選んだものを返す', async () => {
    const { props, container } = setup();
    fireEvent.click(button(container, 'insert-id'));
    const child = await screen.findByText('Child');
    expect(screen.queryByText('Self')).toBeNull();
    const names = Array.from(child.closest('ul').querySelectorAll('li')).map((li) => li.textContent);
    expect(names).toEqual(['Child', 'Other']);
    fireEvent.click(child);
    expect(props.onInsertId).toHaveBeenCalledWith(expect.objectContaining({ id: 'child', type: 'diagram' }));
  });

  it('ID 挿入は Ctrl+T でも開く', async () => {
    setup();
    fireEvent.keyDown(document, { key: 't', ctrlKey: true });
    expect(await screen.findByText('Other')).toBeTruthy();
  });

  it('囲みを選ぶと種類を返す', () => {
    const { props, container } = setup();
    fireEvent.click(button(container, 'alerts'));
    fireEvent.click(screen.getByText(/NOTE/));
    expect(props.onInsertAlert).toHaveBeenCalledWith('NOTE');
  });

  it('その他メニューからフォント・外部エディタ・ダウンロードを呼べる', async () => {
    const { props, container } = setup();
    const more = container.querySelector('.buttonBarRight button.editorBtn');

    fireEvent.click(more);
    fireEvent.click(screen.getByText('editor.fontSetting'));
    expect(props.onFontDialog).toHaveBeenCalled();

    fireEvent.click(more);
    fireEvent.click(screen.getByText('editor.openExternalEditor'));
    expect(props.onRunEditor).toHaveBeenCalled();

    fireEvent.click(more);
    fireEvent.click(screen.getByText('tree.download'));
    fireEvent.click(await screen.findByText('tree.downloadText'));
    expect(props.onDownloadRaw).toHaveBeenCalled();
    // 選んだらメニューは閉じる
    await waitFor(() => expect(screen.queryByText('tree.downloadText')).toBeNull());
  });

  it('ダウンロードできない種類では、その他メニューにダウンロードを出さない', () => {
    const { container } = setup({ isNote: false, canDownload: false });
    fireEvent.click(container.querySelector('.buttonBarRight button.editorBtn'));
    expect(screen.getByText('editor.fontSetting')).toBeTruthy();
    expect(screen.queryByText('tree.download')).toBeNull();
  });
  describe('幅に収まらないとき', () => {
    // 左の並びは右端 100。key が hiddenKeys にあるボタンだけ右端を 200 にしてはみ出させる
    let spy;
    const overflow = (hiddenKeys) => {
      spy = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function () {
        if (this.classList.contains('buttonBarLeft')) return { left: 0, right: 100 };
        return { left: 0, right: hiddenKeys.includes(this.dataset?.overflowKey) ? 200 : 50 };
      });
    };
    afterEach(() => spy?.mockRestore());
    const overflowButton = (container) => button(container, 'toolbar-overflow');

    it('隠れたボタンを隠し、隠れた場所に出すメニューに並べる', () => {
      overflow(['bullet-list', 'alerts', 'table-edit']);
      const { props, container } = setup();
      expect(button(container, 'bullet-list').style.visibility).toBe('hidden');
      expect(button(container, 'quote').style.visibility).toBe('');
      // 見えている最後のボタンの右に置く
      expect(overflowButton(container).style.left).toBe('52px');

      fireEvent.click(overflowButton(container));
      const labels = Array.from(document.querySelectorAll('[role="menuitem"]')).map((li) => li.textContent);
      expect(labels).toEqual(['editor.bulletList', 'editor.alerts▶', 'editor.tableEdit']);

      fireEvent.click(screen.getByText('editor.bulletList'));
      expect(props.onBulletList).toHaveBeenCalled();

      fireEvent.click(overflowButton(container));
      fireEvent.click(screen.getByText('editor.tableEdit'));
      expect(props.onTableEdit).toHaveBeenCalled();
    });

    it('囲みはサブメニューから種類を選ぶ', async () => {
      overflow(['alerts']);
      const { props, container } = setup();
      fireEvent.click(overflowButton(container));
      fireEvent.click(screen.getByText('editor.alerts'));
      fireEvent.click(await screen.findByText(/WARNING/));
      expect(props.onInsertAlert).toHaveBeenCalledWith('WARNING');
    });

    it('メニューを持つボタンは、隠れた場所のメニューから選ぶとそのメニューを開く', async () => {
      overflow(['outline', 'snippet', 'insert-id']);
      const { props, container } = setup();

      fireEvent.click(overflowButton(container));
      fireEvent.click(screen.getByText('editor.outline'));
      fireEvent.click(await screen.findByText('Second'));
      expect(props.onJumpToLine).toHaveBeenCalledWith(5);

      fireEvent.click(overflowButton(container));
      fireEvent.click(screen.getByText('editor.insertSnippet'));
      fireEvent.click(await screen.findByText('Snippet 1'));
      expect(props.onInsertSnippet).toHaveBeenCalledWith('BODY');

      fireEvent.click(overflowButton(container));
      fireEvent.click(screen.getByText('editor.insertId'));
      fireEvent.click(await screen.findByText('Other'));
      expect(props.onInsertId).toHaveBeenCalledWith(expect.objectContaining({ id: 'other' }));
    });

    it('収まっていればメニューのボタンを出さず、その他メニューも変えない', () => {
      overflow([]);
      const { container } = setup();
      expect(overflowButton(container)).toBeNull();
      fireEvent.click(container.querySelector('.buttonBarRight button.editorBtn'));
      expect(screen.queryByText('editor.bulletList')).toBeNull();
      expect(screen.getByText('editor.fontSetting')).toBeTruthy();
    });
  });
});
