/**
 * @file TvBar.test.tsx
 * @description The TV bar: nothing without a TV playing; with one, what plays and where, the controls, and Open going
 * to the player for what the TV plays now.
 * Used by: vitest.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TvNow } from '@/api/types';

const tvControl = vi.fn();
vi.mock('@/api/reel', () => ({ reel: { tvs: () => Promise.resolve({ devices: [] }), tvControl: (id: string, body: unknown) => tvControl(id, body) } }));

const { TvBand, TvCapsule } = await import('./TvBar');
const { useTvBar } = await import('./store');

const NOW: TvNow = {
  device_id: 'tv1',
  device: 'Living Room',
  state: 'paused',
  position: 600,
  duration: 2400,
  error: '',
  file_id: 'f2',
  episode_id: 'e2',
  item: { title_id: 't1', episode_id: 'e2', file_id: 'f2', kind: 'series', title: 'Severance', subtitle: 'S2 E4 · Woe’s Hollow', backdrop: '', poster: '', logo: '', still: '/still.jpg' },
  next: null,
  subtitle: '',
  subtitles: [],
  audio: [],
  summary: '',
  by: '',
  by_id: '',
  version: 1,
};

async function renderWith(bar: () => React.ReactNode) {
  const root = createRootRoute();
  const home = createRoute({ getParentRoute: () => root, path: '/', component: bar });
  const play = createRoute({ getParentRoute: () => root, path: '/play/$fileId', component: () => <p>Player</p> });
  const router = createRouter({ routeTree: root.addChildren([home, play]), history: createMemoryHistory({ initialEntries: ['/'] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  tvControl.mockReset();
  useTvBar.setState({ device: null, now: null, at: 0, paired: 1, skipTo: null });
});

describe('TvBand', () => {
  it('shows nothing while no TV plays Reel', async () => {
    await renderWith(() => <TvBand />);
    expect(screen.queryByTestId('tvbar')).toBeNull();
    expect(document.documentElement.dataset.tvbarShown).toBeUndefined();
  });

  it('shows what plays where, drives the TV and opens the player for it', async () => {
    act(() => useTvBar.setState({ device: { id: 'tv1', name: 'Living Room' }, now: NOW, at: Date.now() }));
    const router = await renderWith(() => <TvBand />);
    expect(await screen.findByText('Severance')).toBeTruthy();
    expect(screen.getByText('S2 E4 · Woe’s Hollow · On Living Room')).toBeTruthy();
    expect(screen.getByTestId('tvbar-elapsed').textContent).toBe('10:00');
    expect(document.documentElement.dataset.tvbarShown).toBe('true');
    tvControl.mockResolvedValue({ ...NOW, state: 'playing' });
    fireEvent.click(screen.getByRole('button', { name: 'Play' }));
    expect(tvControl).toHaveBeenCalledWith('tv1', { action: 'resume' });
    fireEvent.click(screen.getByTestId('tvbar-open'));
    await screen.findByText('Player');
    expect(router.state.location.href).toBe('/play/f2?episode=e2');
  });
});

describe('TvCapsule', () => {
  it('offers Stop only while paused', async () => {
    act(() => useTvBar.setState({ device: { id: 'tv1', name: 'Living Room' }, now: NOW, at: Date.now() }));
    await renderWith(() => <TvCapsule />);
    expect(await screen.findByText('Severance · S2 E4')).toBeTruthy();
    expect(screen.getByText('On Living Room · 30 min left')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Stop playing on Living Room' })).toBeTruthy();
    act(() => useTvBar.setState({ now: { ...NOW, state: 'playing' } }));
    expect(screen.queryByRole('button', { name: 'Stop playing on Living Room' })).toBeNull();
  });
});
