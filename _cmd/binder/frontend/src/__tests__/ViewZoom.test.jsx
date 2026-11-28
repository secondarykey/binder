import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, act } from '@testing-library/react';
import {
  ZOOM_STEPS, stepZoom, formatZoom, zoomFontSize, wheelPixels, createWheelStepper, isZoomResetKey,
} from '@shared/editor/view-zoom';
import { useViewZoom } from '@shared/editor/useViewZoom';
import ZoomIndicator, { ZOOM_INDICATOR_DURATION } from '@shared/editor/ZoomIndicator';
import HTMLFrame from '@shared/editor/HTMLFrame';
import { cssZoomOf } from '@shared/editor/pan-zoom';

describe('view-zoom', () => {
  it('steps through the zoom levels and stops at both ends', () => {
    expect(stepZoom(1, 1)).toBe(1.1);
    expect(stepZoom(1, -1)).toBe(0.9);
    expect(stepZoom(1.1, 1)).toBe(1.25);
    expect(stepZoom(ZOOM_STEPS[ZOOM_STEPS.length - 1], 1)).toBe(3);
    expect(stepZoom(ZOOM_STEPS[0], -1)).toBe(0.5);
    // 刻みに無い倍率からは隣の刻みへ
    expect(stepZoom(1.05, 1)).toBe(1.1);
    expect(stepZoom(1.05, -1)).toBe(1);
    expect(stepZoom(1.2, 0)).toBe(1.2);
  });

  it('formats the zoom as a percentage', () => {
    expect(formatZoom(1)).toBe('100%');
    expect(formatZoom(1.1)).toBe('110%');
    expect(formatZoom(0.67)).toBe('67%');
  });

  it('multiplies the font size without touching the setting', () => {
    expect(zoomFontSize(14, 1.1)).toBe('15.4px');
    expect(zoomFontSize('16px', 1.25)).toBe('20px');
    expect(zoomFontSize(undefined, 1.1)).toBeUndefined();
    expect(zoomFontSize('', 1.1)).toBeUndefined();
  });

  it('converts line and page wheel deltas to pixels', () => {
    expect(wheelPixels({ deltaY: -100, deltaMode: 0 })).toBe(-100);
    expect(wheelPixels({ deltaY: -3, deltaMode: 1 })).toBe(-120);
    expect(wheelPixels({ deltaY: 1, deltaMode: 2 })).toBe(800);
  });

  it('accumulates small wheel deltas (trackpad) before stepping', () => {
    const step = createWheelStepper();
    // マウスの 1 ノッチは 1 段。手前（負）で拡大
    expect(step(-100, 0)).toBe(1);
    expect(step(100, 1000)).toBe(-1);
    // 小さい量は溜まってから 1 段
    expect(step(-20, 2000)).toBe(0);
    expect(step(-20, 2010)).toBe(0);
    expect(step(-20, 2020)).toBe(1);
    // 間が空いたら溜めた量を捨てる
    expect(step(-40, 3000)).toBe(0);
    expect(step(-40, 4000)).toBe(0);
  });

  it('recognizes Ctrl+0 (and Cmd+0)', () => {
    expect(isZoomResetKey({ ctrlKey: true, key: '0' })).toBe(true);
    expect(isZoomResetKey({ metaKey: true, key: '0' })).toBe(true);
    expect(isZoomResetKey({ ctrlKey: true, key: '0', code: 'Numpad0' })).toBe(true);
    expect(isZoomResetKey({ key: '0' })).toBe(false);
    expect(isZoomResetKey({ ctrlKey: true, shiftKey: true, key: '0' })).toBe(false);
    expect(isZoomResetKey({ ctrlKey: true, key: '1' })).toBe(false);
  });
});

// useViewZoom を付けたペインと ZoomIndicator
function Pane({ enabled = true, child }) {
  const view = useViewZoom({ enabled });
  return (
    <div data-testid="pane" ref={view.ref} style={{ position: 'relative' }}>
      <span data-testid="zoom">{view.zoom}</span>
      {child}
      <ZoomIndicator view={view} labels={{ zoomIn: 'In', zoomOut: 'Out', reset: 'Reset' }} />
    </div>
  );
}

const ctrlWheel = (el, deltaY, props = {}) => {
  const e = new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY, ctrlKey: true, ...props });
  act(() => { el.dispatchEvent(e); });
  return e;
};

describe('useViewZoom / ZoomIndicator', () => {
  beforeEach(() => { vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); });

  it('changes the zoom with Ctrl+wheel and shows it for 3 seconds', () => {
    render(<Pane />);
    const pane = screen.getByTestId('pane');
    expect(document.querySelector('.viewZoomIndicator')).toBeNull();

    const e = ctrlWheel(pane, -100);
    expect(e.defaultPrevented).toBe(true);
    expect(screen.getByTestId('zoom').textContent).toBe('1.1');
    expect(document.querySelector('.viewZoomValue').textContent).toBe('110%');

    act(() => { vi.advanceTimersByTime(ZOOM_INDICATOR_DURATION - 100); });
    expect(document.querySelector('.viewZoomIndicator')).not.toBeNull();
    act(() => { vi.advanceTimersByTime(200); });
    expect(document.querySelector('.viewZoomIndicator')).toBeNull();
  });

  it('ignores the wheel without Ctrl, when disabled, or when a child handled it', () => {
    const { rerender } = render(<Pane child={<div data-testid="diagram" />} />);
    const pane = screen.getByTestId('pane');

    const plain = new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY: -100 });
    act(() => { pane.dispatchEvent(plain); });
    expect(plain.defaultPrevented).toBe(false);

    // 図の拡大のように中で処理済みのもの
    const diagram = screen.getByTestId('diagram');
    diagram.addEventListener('wheel', (ev) => ev.preventDefault());
    ctrlWheel(diagram, -100);
    expect(screen.getByTestId('zoom').textContent).toBe('1');

    rerender(<Pane enabled={false} />);
    const e = ctrlWheel(pane, -100);
    expect(e.defaultPrevented).toBe(false);
    expect(screen.getByTestId('zoom').textContent).toBe('1');
  });

  it('works with the buttons and resets with Ctrl+0', () => {
    render(<Pane />);
    const pane = screen.getByTestId('pane');
    ctrlWheel(pane, 100);
    expect(document.querySelector('.viewZoomValue').textContent).toBe('90%');

    fireEvent.click(screen.getByRole('button', { name: 'In' }));
    fireEvent.click(screen.getByRole('button', { name: 'In' }));
    expect(document.querySelector('.viewZoomValue').textContent).toBe('110%');
    fireEvent.click(screen.getByRole('button', { name: 'Out' }));
    expect(document.querySelector('.viewZoomValue').textContent).toBe('100%');

    fireEvent.click(screen.getByRole('button', { name: 'In' }));
    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(screen.getByTestId('zoom').textContent).toBe('1');

    ctrlWheel(pane, -100);
    act(() => { fireEvent.keyDown(pane, { key: '0', ctrlKey: true }); });
    expect(screen.getByTestId('zoom').textContent).toBe('1');
  });

  it('stays while hovered and restarts the countdown after each change', () => {
    render(<Pane />);
    const pane = screen.getByTestId('pane');
    ctrlWheel(pane, -100);

    const box = document.querySelector('.viewZoomIndicator');
    fireEvent.mouseEnter(box);
    act(() => { vi.advanceTimersByTime(ZOOM_INDICATOR_DURATION * 2); });
    expect(document.querySelector('.viewZoomIndicator')).not.toBeNull();
    fireEvent.mouseLeave(box);

    act(() => { vi.advanceTimersByTime(ZOOM_INDICATOR_DURATION - 500); });
    ctrlWheel(pane, -100);
    act(() => { vi.advanceTimersByTime(ZOOM_INDICATOR_DURATION - 500); });
    expect(document.querySelector('.viewZoomIndicator')).not.toBeNull();
    act(() => { vi.advanceTimersByTime(600); });
    expect(document.querySelector('.viewZoomIndicator')).toBeNull();
  });

  it('keeps the editor focus when a button is pressed', () => {
    render(<Pane />);
    ctrlWheel(screen.getByTestId('pane'), -100);
    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
    screen.getByRole('button', { name: 'In' }).dispatchEvent(down);
    expect(down.defaultPrevented).toBe(true);
  });
});

describe('HTMLFrame zoom', () => {
  const makeDoc = () => new DOMParser().parseFromString('<html><head></head><body><p>x</p></body></html>', 'text/html');

  it('applies the zoom to the document root', () => {
    const doc = makeDoc();
    new HTMLFrame({ zoom: 1.25 }).applyZoom(doc);
    expect(doc.documentElement.style.zoom).toBe('1.25');
    new HTMLFrame({ zoom: 1 }).applyZoom(doc);
    expect(doc.documentElement.style.zoom).toBe('');
  });

  it('passes Ctrl+wheel and Ctrl+0 inside the iframe to the callbacks', () => {
    const doc = makeDoc();
    const onZoomWheel = vi.fn();
    const onZoomReset = vi.fn();
    new HTMLFrame({ onZoomWheel, onZoomReset }).postProcess(doc);

    const e = new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY: -100, ctrlKey: true });
    doc.body.dispatchEvent(e);
    expect(onZoomWheel).toHaveBeenCalledTimes(1);
    expect(e.defaultPrevented).toBe(true);

    // Ctrl 無し・図が処理済みのものは渡さない
    doc.body.dispatchEvent(new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY: -100 }));
    const p = doc.querySelector('p');
    p.addEventListener('wheel', (ev) => ev.preventDefault());
    p.dispatchEvent(new WheelEvent('wheel', { bubbles: true, cancelable: true, deltaY: -100, ctrlKey: true }));
    expect(onZoomWheel).toHaveBeenCalledTimes(1);

    doc.body.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, key: '0', ctrlKey: true }));
    expect(onZoomReset).toHaveBeenCalledTimes(1);
  });

  it('lets pan-zoom read the preview zoom', () => {
    const doc = makeDoc();
    const p = doc.querySelector('p');
    expect(cssZoomOf(p)).toBe(1);
    doc.documentElement.style.zoom = '1.5';
    expect(cssZoomOf(p)).toBe(1.5);
  });
});
