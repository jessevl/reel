/**
 * @file ReelMark.test.tsx
 * @description The Reel mark: the glass ticket from 48 px, the flat ticket below, the play mark as the moving part, and the `spinning` flag for the sign-in art.
 */
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { ReelMark } from './ReelMark';

describe('ReelMark', () => {
  it('draws the glass ticket from 48 px and the flat one below', () => {
    const big = render(<ReelMark size={96} />);
    const small = render(<ReelMark size={38} spinning />);
    expect(big.container.querySelector('filter')).not.toBeNull();
    expect(small.container.querySelector('filter')).toBeNull();
    expect(small.container.querySelectorAll('.m1')).toHaveLength(1);
    expect(small.container.querySelector('.reel-mark')?.hasAttribute('data-spinning')).toBe(true);
  });
});
