import { describe, it, expect } from 'vitest';
import { samePath } from '@shared/file-path';

// Lite のタブの重なりの判定（_cmd/shared/frontend/file-path.js）
describe('samePath', () => {
  it('is false when either side is empty (work tabs have no path)', () => {
    expect(samePath(null, 'C:\\a.md')).toBe(false);
    expect(samePath('C:\\a.md', '')).toBe(false);
    expect(samePath(null, null)).toBe(false);
  });

  it('matches identical paths', () => {
    expect(samePath('/home/u/a.md', '/home/u/a.md')).toBe(true);
  });

  it('ignores case and separators for Windows paths', () => {
    expect(samePath('C:\\Users\\U\\Memo.md', 'c:/users/u/memo.md')).toBe(true);
    expect(samePath('\\\\server\\share\\A.md', '//SERVER/share/a.md')).toBe(true);
  });

  it('keeps case and backslashes for other paths', () => {
    expect(samePath('/home/u/Memo.md', '/home/u/memo.md')).toBe(false);
    expect(samePath('/home/u/a\\b.md', '/home/u/a/b.md')).toBe(false);
  });

  it('does not match different files', () => {
    expect(samePath('C:\\a.md', 'C:\\b.md')).toBe(false);
  });
});
