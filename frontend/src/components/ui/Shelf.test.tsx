/**
 * @file Shelf.test.tsx
 * @description Shelf: its items render inside the row it scrolls, as a list when asked, and its arrow buttons stay out
 * of the tab order and away from assistive technology (the row itself scrolls by keyboard and touch).
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Shelf } from './Shelf';

describe('Shelf', () => {
  it('renders its items in a labelled list', () => {
    render(
      <Shelf list label="Cast">
        <li>One</li>
        <li>Two</li>
      </Shelf>,
    );
    const list = screen.getByRole('list', { name: 'Cast' });
    expect(list.querySelectorAll('li')).toHaveLength(2);
    expect(list.closest('.reel-shelf-scroll')).not.toBeNull();
  });

  it('keeps the arrows out of the tab order', () => {
    const { container } = render(
      <Shelf>
        <div>One</div>
      </Shelf>,
    );
    const arrows = container.querySelectorAll('.reel-shelf-arrow');
    expect(arrows).toHaveLength(2);
    arrows.forEach((a) => {
      expect(a.getAttribute('tabindex')).toBe('-1');
      expect(a.getAttribute('aria-hidden')).toBe('true');
    });
  });
});
