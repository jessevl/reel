/**
 * @file SearchPalette.test.tsx
 * @description The palette: results with their states, the kind filter, Add and follow by key and by button, Show more,
 * people, keyboard (arrows, Enter, Escape, Tab trap) and focus restore. The API and the router are stubbed.
 * Used by: vitest.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import type { Card, DiscoverItem } from '@/api/types';

const navigate = vi.fn();
const openTitle = vi.fn();
const addAndFollow = vi.fn();
const discoverSearch = vi.fn();
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
vi.mock('@/components/title/openTitle', () => ({ useOpenTitle: () => openTitle }));
vi.mock('@/components/discover/actions', () => ({ addAndFollow: (...a: unknown[]) => addAndFollow(...a) }));
vi.mock('@/api/reel', () => ({ reel: { discoverSearch: (...a: unknown[]) => discoverSearch(...a) } }));
vi.mock('./settingsIndex', () => ({ settingsIndex: () => Promise.resolve([]), matchSettings: () => [] }));
vi.mock('@/stores/auth', () => ({ useIsAdmin: () => true }));
vi.mock('@/components/discover/useLoad', () => ({ useDebounced: <T,>(v: T) => v }));

import { SearchPalette } from './SearchPalette';

const item = (over: Partial<DiscoverItem>): DiscoverItem => ({ tmdb_id: 1, kind: 'film', title: 'Dune', original_title: '', year: 2021, date: '', poster: '', backdrop: '', overview: '', rating: 0, votes: 0, library: null, watchlist: false, ...over });
const card = { id: 'c1', kind: 'film', title: 'Dune Library', year: 1984, tmdb_id: 9, poster: '', state: 'available', match: 'ok', active: 0, missing: 0, progress: 0 } as unknown as Card;

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
  discoverSearch.mockResolvedValue({
    library: [card],
    results: [item({ tmdb_id: 1 }), item({ tmdb_id: 2, kind: 'series', title: 'Dune Prophecy', library: { id: 'x', state: 'downloading', progress: 41 } })],
    people: [{ id: 77, name: 'Denis Villeneuve', department: 'Directing', picture: '' }],
    more: true,
  });
});

describe('SearchPalette', () => {
  it('shows library, TMDB with states, and people', async () => {
    render(<SearchPalette initial="dune" onClose={() => undefined} />);
    expect(await screen.findByText('Dune Library')).toBeTruthy();
    expect(screen.getByText('Dune Prophecy')).toBeTruthy();
    expect(screen.getByText('41%')).toBeTruthy();
    expect(screen.getByText('Denis Villeneuve')).toBeTruthy();
    expect(screen.getByText('Available')).toBeTruthy();
  });

  it('filters by kind', async () => {
    render(<SearchPalette initial="dune" onClose={() => undefined} />);
    await screen.findByText('Dune Prophecy');
    fireEvent.click(screen.getByRole('radio', { name: 'Films' }));
    expect(screen.queryByText('Dune Prophecy')).toBeNull();
    expect(screen.queryByText('Denis Villeneuve')).toBeNull();
  });

  it('moves with arrows, opens with Enter and adds with Ctrl+Enter', async () => {
    const onClose = vi.fn();
    render(<SearchPalette initial="dune" onClose={onClose} />);
    await screen.findByText('Dune Prophecy');
    const box = screen.getByRole('searchbox');
    // The results may still be settling on a slow machine: the first one must be active before a key moves it.
    await waitFor(() => expect(screen.getByRole('option', { name: /Dune Library/ }).getAttribute('aria-selected')).toBe('true'));
    fireEvent.keyDown(box, { key: 'ArrowDown' });
    await waitFor(() => expect(box.getAttribute('aria-activedescendant')).toBe('pal-t-film:1'));
    fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true });
    expect(addAndFollow).toHaveBeenCalledTimes(1);
    expect(addAndFollow.mock.calls[0][0].tmdb_id).toBe(1);
    fireEvent.keyDown(box, { key: 'ArrowUp' });
    fireEvent.keyDown(box, { key: 'Enter' });
    expect(openTitle).toHaveBeenCalledWith({ id: 'c1', kind: 'film', tmdbId: 9 });
    expect(onClose).toHaveBeenCalled();
  });

  it('adds with the Add button without opening the title', async () => {
    render(<SearchPalette initial="dune" onClose={() => undefined} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Add and follow Dune' }));
    expect(addAndFollow).toHaveBeenCalledTimes(1);
    expect(openTitle).not.toHaveBeenCalled();
  });

  it('loads the next page on Show more', async () => {
    render(<SearchPalette initial="dune" onClose={() => undefined} />);
    discoverSearch.mockResolvedValueOnce({ library: [], results: [item({ tmdb_id: 3, title: 'Dune Part Two' })], people: [], more: false });
    fireEvent.click(await screen.findByText('Show more from TMDB'));
    expect(await screen.findByText('Dune Part Two')).toBeTruthy();
    expect(discoverSearch.mock.calls[1][1]).toBe(2);
    await waitFor(() => expect(screen.queryByText('Show more from TMDB')).toBeNull());
  });

  it('closes on Escape and keeps Tab inside', async () => {
    const onClose = vi.fn();
    render(<SearchPalette onClose={onClose} />);
    const dialog = screen.getByRole('dialog');
    const box = screen.getByRole('searchbox');
    expect(document.activeElement).toBe(box);
    fireEvent.keyDown(box, { key: 'Tab', shiftKey: true });
    expect(dialog.contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(box, { key: 'Escape' });
    expect(onClose).toHaveBeenCalled();
  });

  it('returns the focus to what opened it', () => {
    const opener = document.createElement('button');
    document.body.append(opener);
    opener.focus();
    const { unmount } = render(<SearchPalette onClose={() => undefined} />);
    unmount();
    expect(document.activeElement).toBe(opener);
  });
});
