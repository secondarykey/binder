import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render } from '@testing-library/react';
import { GetFontNames } from '../../bindings/binder/api/shared/shared';

vi.mock('../../bindings/binder/api/shared/shared', () => ({
  GetFontNames: vi.fn(() => Promise.resolve([])),
}));

import FontDialog from '../dialogs/FontDialog';

describe('FontDialog (Binder)', () => {
  beforeEach(() => {
    GetFontNames.mockClear();
  });

  // エディタは閉じたダイアログを最初から置いている。置いただけでフォントを全部開かない
  it('閉じている間はフォント名を取らず、開いたときに 1 回だけ取る', () => {
    const { rerender } = render(<FontDialog show={false} font={{}} onClose={() => {}} />);
    expect(GetFontNames).not.toHaveBeenCalled();

    rerender(<FontDialog show={true} font={{}} onClose={() => {}} />);
    expect(GetFontNames).toHaveBeenCalledTimes(1);

    rerender(<FontDialog show={false} font={{}} onClose={() => {}} />);
    rerender(<FontDialog show={true} font={{}} onClose={() => {}} />);
    expect(GetFontNames).toHaveBeenCalledTimes(1);
  });

  it('renders without crashing when shown', () => {
    const { container } = render(
      <FontDialog show={true} font={{}} onClose={() => {}} />
    );
    expect(container).toBeTruthy();
  });
});
