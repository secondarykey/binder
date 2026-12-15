import { describe, it, expect, vi } from 'vitest';
import { render, fireEvent, act, waitFor } from '@testing-library/react';
import { MemoryRouter, Routes, Route, useNavigate } from 'react-router';
import Event, { EventContext } from '../Event';

// 読み込みの順序を確かめるテスト用に、OpenNote だけ差し替える。
// ほかは生成されたバインディングのままで、setup.js の @wailsio/runtime のモック（Call.ByID）を通る
vi.mock('../../bindings/binder/api/app', async (importOriginal) => ({
  ...(await importOriginal()),
  OpenNote: vi.fn(() => Promise.resolve('')),
  OpenTemplate: vi.fn(() => Promise.resolve('')),
  GetSnippets: vi.fn(() => Promise.resolve({ markdowns: [], diagrams: [], templates: [] })),
}));

import Component from '../components/editor/Component';
import { OpenNote, OpenTemplate } from '../../bindings/binder/api/app';

describe('EditorComponent', () => {
  it('renders without crashing', () => {
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/note/test-id']}>
          <Component />
        </MemoryRouter>
      </EventContext.Provider>
    );
    expect(container).toBeTruthy();
  });

  // ツールバー・ステータスバーは別の部品（EditorToolbar / PreviewToolbar / ParseStatusBar）。
  // エディタ本体から正しくつながっていることを、ノートのルートで描画して確かめる
  it('ノートを開くと、切り出した部品がつながって描画される', async () => {
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/test-id']}>
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );

    // エディタのツールバー（ノートなので書式ボタンが出る）
    expect(container.querySelector('#editorMenu button[aria-label="bold"]')).toBeTruthy();
    expect(container.querySelector('#editorMenu button[aria-label="insert-id"]')).toBeTruthy();
    // プレビューのツールバーとステータスバー
    expect(container.querySelector('#previewMenu button[aria-label="download"]')).toBeTruthy();
    expect(container.querySelector('#parseStatusBar .parseStatusText')).toBeTruthy();
    // スプリッター 2 本
    expect(container.querySelector('#splitter')).toBeTruthy();
    expect(container.querySelector('#treeSplitter')).toBeTruthy();

    // 読み終えるのを待つ（読んでいる間は本文へ挿入しない）
    await act(async () => {});

    // 書式ボタン・表示の切り替えを押しても例外にならない（エディタ本体のハンドラまで届く）
    // jsdom には execCommand が無いので差し替える。呼ばれたことが、本体の挿入処理まで届いた証拠になる
    document.execCommand = vi.fn();
    fireEvent.click(container.querySelector('#editorMenu button[aria-label="bold"]'));
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '****');
    fireEvent.click(container.querySelector('#editorMenu button[value="viewer"]'));
    expect(container.querySelector('#dataViewer').classList.contains('hidden')).toBe(true);
    fireEvent.click(container.querySelector('#editorMenu button[value="viewer"]'));
    expect(container.querySelector('#dataViewer').classList.contains('hidden')).toBe(false);
  });

  // 表の編集は、ダイアログが閉じ切ってから insertIntoEditor（execCommand）で入れる（Ctrl+Z で戻せる）
  it('表の編集を閉じたら、閉じ切ってから表の範囲へ入れる', async () => {
    const body = 'x\n\n|a|b|\n|-|-|\n|1|2|\n\ny';
    OpenNote.mockImplementation(() => Promise.resolve(body));
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container, getByRole } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/table']}>
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');
    await waitFor(() => expect(editor().value).toBe(body));

    const calls = [];
    document.execCommand = vi.fn((cmd, _ui, str) => {
      calls.push({ cmd, str, start: editor().selectionStart, end: editor().selectionEnd });
    });
    editor().setSelectionRange(4, 4);
    fireEvent.click(container.querySelector('#editorMenu button[aria-label="table-edit"]'));
    const dialog = getByRole('dialog');
    fireEvent.click(dialog.querySelector('button[aria-label="close"]'));
    // ダイアログが閉じ切るまでは入れない
    expect(document.execCommand).not.toHaveBeenCalled();
    await waitFor(() => expect(document.execCommand).toHaveBeenCalled());
    const start = body.indexOf('|a|');
    const end = body.indexOf('\n\ny');
    expect(calls).toEqual([{
      cmd: 'insertText',
      str: '| a | b |\n| --- | --- |\n| 1 | 2 |',
      start, end,
    }]);

    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  it('表を変えずに閉じたら、本文へ入れない', async () => {
    const body = '| a | b |\n| --- | --- |\n| 1 | 2 |';
    OpenNote.mockImplementation(() => Promise.resolve(body));
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container, getByRole, queryByRole } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/table2']}>
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');
    await waitFor(() => expect(editor().value).toBe(body));

    document.execCommand = vi.fn();
    editor().setSelectionRange(2, 2);
    fireEvent.click(container.querySelector('#editorMenu button[aria-label="table-edit"]'));
    fireEvent.click(getByRole('dialog').querySelector('button[aria-label="close"]'));
    await waitFor(() => expect(queryByRole('dialog')).toBeNull());
    await act(async () => {});
    expect(document.execCommand).not.toHaveBeenCalled();
    expect(editor().value).toBe(body);

    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  // 元に戻す記録はノートごと。切り替えて戻ってきても Ctrl+Z で戻せる
  it('ノートを切り替えて戻ってきても、Ctrl+Z で戻せる', async () => {
    const bodies = { u1: 'ONE', u2: 'TWO' };
    OpenNote.mockImplementation((id) => Promise.resolve(bodies[id]));
    let nav;
    const Nav = () => { nav = useNavigate(); return null; };
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/u1']}>
          <Nav />
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');
    await waitFor(() => expect(editor().value).toBe('ONE'));
    fireEvent.change(editor(), { target: { value: 'ONE!' } });
    // 保存した本文を次に開いたときに返す
    bodies.u1 = 'ONE!';

    await act(async () => { nav('/editor/note/u2'); });
    await waitFor(() => expect(editor().value).toBe('TWO'));
    // 別のノートでは、前のノートの記録で戻さない
    fireEvent.keyDown(editor(), { key: 'z', ctrlKey: true });
    expect(editor().value).toBe('TWO');

    await act(async () => { nav('/editor/note/u1'); });
    await waitFor(() => expect(editor().value).toBe('ONE!'));
    fireEvent.keyDown(editor(), { key: 'z', ctrlKey: true });
    expect(editor().value).toBe('ONE');
    fireEvent.keyDown(editor(), { key: 'y', ctrlKey: true });
    expect(editor().value).toBe('ONE!');

    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  it('戻ってきたノートが外で変わっていたら、前の記録では戻さない', async () => {
    const bodies = { v1: 'ONE', v2: 'TWO' };
    OpenNote.mockImplementation((id) => Promise.resolve(bodies[id]));
    let nav;
    const Nav = () => { nav = useNavigate(); return null; };
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/v1']}>
          <Nav />
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');
    await waitFor(() => expect(editor().value).toBe('ONE'));
    fireEvent.change(editor(), { target: { value: 'ONE!' } });

    await act(async () => { nav('/editor/note/v2'); });
    await waitFor(() => expect(editor().value).toBe('TWO'));
    // 離れている間に外（AI・別のツールなど）で書き換わった
    bodies.v1 = 'CHANGED';
    await act(async () => { nav('/editor/note/v1'); });
    await waitFor(() => expect(editor().value).toBe('CHANGED'));
    fireEvent.keyDown(editor(), { key: 'z', ctrlKey: true });
    expect(editor().value).toBe('CHANGED');

    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  // ノートからノートへ移るとき、読み終えるまで前の本文を出したままにする（空を挟むと点滅する）
  it('ノートを切り替えても、読み終えるまで本文を空にしない', async () => {
    const pending = {};
    OpenNote.mockImplementation((id) => new Promise((resolve) => { pending[id] = resolve; }));

    let nav;
    const Nav = () => { nav = useNavigate(); return null; };
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/a']}>
          <Nav />
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');

    await act(async () => { pending.a('AAA'); });
    await waitFor(() => expect(editor().value).toBe('AAA'));

    // b を読んでいる間は a の本文のまま。その間の入力は受け付けない（b の ID で保存させない）
    await act(async () => { nav('/editor/note/b'); });
    expect(editor().value).toBe('AAA');
    fireEvent.change(editor(), { target: { value: 'AAAx' } });
    expect(editor().value).toBe('AAA');
    // ツールバーからの挿入も同じ（打鍵と同じく、前の本文に入れたものを b の ID で保存させない）
    document.execCommand = vi.fn();
    fireEvent.click(container.querySelector('#editorMenu button[aria-label="bold"]'));
    expect(document.execCommand).not.toHaveBeenCalled();

    await act(async () => { pending.b('BBB'); });
    await waitFor(() => expect(editor().value).toBe('BBB'));
    // キー操作（Tab）は共有のハンドラが本文を書き換え、本体の state まで届く
    editor().setSelectionRange(0, 0);
    fireEvent.keyDown(editor(), { key: 'Tab' });
    expect(editor().value).toBe('    BBB');
    await act(async () => {});
    expect(editor().value).toBe('    BBB');
    // 読み終えたら挿入できる
    fireEvent.click(container.querySelector('#editorMenu button[aria-label="bold"]'));
    expect(document.execCommand).toHaveBeenCalledWith('insertText', false, '****');

    // 追い越された読み込み（c を開いたあとで届いた b の再読込）は捨てる
    await act(async () => { nav('/editor/note/b2'); });
    await act(async () => { nav('/editor/note/c'); });
    await act(async () => { pending.c('CCC'); });
    await act(async () => { pending.b2('STALE'); });
    expect(editor().value).toBe('CCC');

    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  // テンプレートとノートで同じ ID がありうる（blog のプリセットはどちらも index）。
  // テンプレートの index からノートの index へ移ったら、ノートを読み直す（テンプレートの本文をノートとして出さない）
  it('同じ ID のテンプレートからノートへ移ったら、ノートを読み直す', async () => {
    OpenTemplate.mockImplementation(() => Promise.resolve('TEMPLATE'));
    OpenNote.mockImplementation(() => Promise.resolve('NOTE'));
    let nav;
    const Nav = () => { nav = useNavigate(); return null; };
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/template/index']}>
          <Nav />
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');
    await waitFor(() => expect(editor().value).toBe('TEMPLATE'));

    await act(async () => { nav('/editor/note/index'); });
    await waitFor(() => expect(editor().value).toBe('NOTE'));
    expect(OpenNote).toHaveBeenCalledWith('index');

    // 戻ればテンプレートを読み直す
    await act(async () => { nav('/editor/template/index'); });
    await waitFor(() => expect(editor().value).toBe('TEMPLATE'));

    OpenTemplate.mockImplementation(() => Promise.resolve(''));
    OpenNote.mockImplementation(() => Promise.resolve(''));
  });

  // テンプレートを読んでいる間に同じ ID のノートへ移ったら、遅れて届いたテンプレートの本文は捨てる
  it('同じ ID のノートへ移ったあとに届いたテンプレートの本文は捨てる', async () => {
    const pending = {};
    OpenTemplate.mockImplementation(() => new Promise((resolve) => { pending.template = resolve; }));
    OpenNote.mockImplementation(() => new Promise((resolve) => { pending.note = resolve; }));
    let nav;
    const Nav = () => { nav = useNavigate(); return null; };
    const evt = new Event();
    evt.register('test', Event.InsertText, () => {});
    evt.register('test', Event.ShowMessage, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/template/index']}>
          <Nav />
          <Routes>
            <Route path="/editor/:mode/:id" element={<Component />} />
          </Routes>
        </MemoryRouter>
      </EventContext.Provider>
    );
    const editor = () => container.querySelector('#editor');

    await act(async () => { nav('/editor/note/index'); });
    await act(async () => { pending.note('NOTE'); });
    await waitFor(() => expect(editor().value).toBe('NOTE'));
    await act(async () => { pending.template('TEMPLATE'); });
    expect(editor().value).toBe('NOTE');

    OpenTemplate.mockImplementation(() => Promise.resolve(''));
    OpenNote.mockImplementation(() => Promise.resolve(''));
  });
});
