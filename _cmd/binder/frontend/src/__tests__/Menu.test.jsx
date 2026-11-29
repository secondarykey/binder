import { describe, it, expect, vi } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import Event, { EventContext } from '../Event';

vi.mock('../app/FileMenu', () => ({ default: () => <div>FileMenu</div> }));
vi.mock('../components/BinderTree', () => ({ default: () => <div>BinderTree</div> }));
vi.mock('../app/TemplateTree', () => ({ default: () => <div>TemplateTree</div> }));
vi.mock('../../bindings/main/window', () => ({
  OpenSearchWindow: vi.fn(),
  OpenAgentWindow: vi.fn(),
}));
vi.mock('../../bindings/binder/api/app', () => ({
  GetConfig: vi.fn(() => Promise.resolve({})),
  GetAgent: vi.fn(() => Promise.resolve({ program: '' })),
}));

import Menu from '../app/Menu';
import { GetAgent } from '../../bindings/binder/api/app';

describe('Menu', () => {
  it('renders without crashing', () => {
    const evt = new Event();
    evt.register('test', Event.ShowMenu, () => {});
    evt.register('test', Event.ToggleSidebar, () => {});
    evt.register('test', Event.ReloadTitle, () => {});
    evt.register('test', Event.ReloadBinderTitle, () => {});
    const { container } = render(
      <EventContext.Provider value={evt}>
        <MemoryRouter>
          <Menu />
        </MemoryRouter>
      </EventContext.Provider>
    );
    expect(container).toBeTruthy();
  });

  // AI アシスタントは、テンプレートと未記録一覧の間に区切りで挟んだ段に出す。コマンドが未設定なら段ごと出さない
  const order = (container) => [...container.querySelector('#binderMenu').querySelectorAll('button[aria-label], hr')]
    .map((e) => (e.tagName === 'HR' ? '|' : e.getAttribute('aria-label')));
  const renderMenu = () => {
    const evt = new Event();
    evt.register('test', Event.ShowMenu, () => {});
    evt.register('test', Event.ToggleSidebar, () => {});
    return render(
      <EventContext.Provider value={evt}>
        <MemoryRouter initialEntries={['/editor/note/index']}>
          <Menu />
        </MemoryRouter>
      </EventContext.Provider>
    );
  };

  it('AI アシスタントはテンプレートと未記録一覧の間の段に出す', async () => {
    GetAgent.mockResolvedValueOnce({ program: 'claude' });
    const { container } = renderMenu();
    await waitFor(() => expect(container.querySelector('button[aria-label="agent"]')).not.toBeNull());
    const o = order(container);
    expect(o.slice(o.indexOf('content'), o.indexOf('content') + 5)).toEqual(['content', '|', 'agent', '|', 'setting']);
  });

  it('コマンドが未設定なら AI アシスタントの段を出さない', async () => {
    GetAgent.mockResolvedValueOnce({ program: '' });
    const { container } = renderMenu();
    await waitFor(() => expect(GetAgent).toHaveBeenCalled());
    const o = order(container);
    expect(o).not.toContain('agent');
    expect(o.slice(o.indexOf('content'), o.indexOf('content') + 3)).toEqual(['content', '|', 'setting']);
  });
});