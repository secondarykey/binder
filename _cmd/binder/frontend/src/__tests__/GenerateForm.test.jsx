import { describe, it, expect } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import Event, { EventContext } from '../Event';
import GenerateForm from '../dialogs/GenerateForm';

describe('GenerateForm', () => {
  it('renders generate form with comment field', () => {
    const evt = new Event();
    evt.register('test', Event.PublishComment, () => {});
    evt.register('test', Event.PublishProgress, () => {});
    render(
      <EventContext.Provider value={evt}>
        <GenerateForm date="2024-01-01" />
      </EventContext.Provider>
    );
    expect(screen.getByRole('textbox')).toBeInTheDocument();
  });

  it('shows the phase and switches to an indeterminate bar while recording', () => {
    const evt = new Event();
    render(
      <EventContext.Provider value={evt}>
        <GenerateForm date="2024-01-01" />
      </EventContext.Provider>
    );

    act(() => { evt.raise(Event.PublishProgress, { running: true, phase: 'write', current: 2, total: 4 }); });
    let bar = screen.getByRole('progressbar');
    expect(bar.getAttribute('aria-valuenow')).toBe('75');
    // テストの i18n にはキーが無いので、キーがそのまま出る
    expect(screen.getByText('publishModal.progressWrite')).toBeInTheDocument();

    act(() => { evt.raise(Event.PublishProgress, { running: true, phase: 'record', current: 4, total: 4 }); });
    bar = screen.getByRole('progressbar');
    expect(bar.hasAttribute('aria-valuenow')).toBe(false);
    expect(screen.getByText('publishModal.progressRecord')).toBeInTheDocument();
  });
});
