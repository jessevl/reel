/**
 * @file store.test.ts
 * @description The TV bar's store: which TV it shows, the running position, skips gathered into one seek, and a TV that
 * stops leaving the bar.
 * Used by: vitest.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TvDevice, TvNow } from '@/api/types';

const tvs = vi.fn();
const tvControl = vi.fn();
vi.mock('@/api/reel', () => ({ reel: { tvs: () => tvs(), tvControl: (id: string, body: unknown) => tvControl(id, body) } }));

const { lookAtTvs, nextLook, pickTv, POLL_NONE, POLL_PLAYING, shownPosition, skip, SKIP_GATHER, stopTv, togglePlay, useTvBar } = await import('./store');

function now(over: Partial<TvNow> = {}): TvNow {
  return {
    device_id: 'tv1',
    device: 'Living Room',
    state: 'playing',
    position: 600,
    duration: 2400,
    error: '',
    file_id: 'f1',
    episode_id: 'e1',
    item: { title_id: 't1', episode_id: 'e1', file_id: 'f1', kind: 'series', title: 'Severance', subtitle: 'S2 E3 · Who Is Alive?', backdrop: '', poster: '', logo: '', still: '' },
    next: null,
    subtitle: '',
    subtitles: [],
    audio: [],
    summary: '',
    by: '',
    by_id: '',
    version: 1,
    ...over,
  };
}

function device(id: string, n: TvNow | null): TvDevice {
  return { id, name: id === 'tv1' ? 'Living Room' : 'Bedroom', model: 'AppleTV14,1', address: '', now: n };
}

beforeEach(() => {
  useTvBar.setState({ device: null, now: null, at: 0, paired: 0, skipTo: null });
  tvs.mockReset();
  tvControl.mockReset();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('pickTv', () => {
  it('keeps the TV it shows, else prefers one that plays', () => {
    const paused = device('tv1', now({ state: 'paused' }));
    const playing = device('tv2', now({ device_id: 'tv2' }));
    expect(pickTv([paused, playing], null)?.id).toBe('tv2');
    expect(pickTv([paused, playing], 'tv1')?.id).toBe('tv1');
    expect(pickTv([device('tv1', null), device('tv2', now({ state: 'stopped' }))], null)).toBeNull();
  });
});

describe('shownPosition', () => {
  it('runs on while playing, stands while paused, and shows a gathered skip', () => {
    const at = 1_000_000;
    expect(shownPosition({ now: now(), at, skipTo: null }, at + 5_000)).toBe(605);
    expect(shownPosition({ now: now({ state: 'paused' }), at, skipTo: null }, at + 5_000)).toBe(600);
    expect(shownPosition({ now: now({ position: 2398 }), at, skipTo: null }, at + 5_000)).toBe(2400);
    expect(shownPosition({ now: now(), at, skipTo: 300 }, at + 5_000)).toBe(300);
  });
});

describe('looking at the TVs', () => {
  it('shows the TV that plays and clears it once nothing does', async () => {
    tvs.mockResolvedValueOnce({ devices: [device('tv1', now())] });
    await lookAtTvs();
    expect(useTvBar.getState().device?.name).toBe('Living Room');
    expect(nextLook(useTvBar.getState())).toBe(POLL_PLAYING);
    tvs.mockResolvedValueOnce({ devices: [device('tv1', null)] });
    await lookAtTvs();
    expect(useTvBar.getState().now).toBeNull();
    useTvBar.setState({ paired: 0 });
    expect(nextLook(useTvBar.getState())).toBe(POLL_NONE);
  });
});

describe('remote control', () => {
  it('gathers quick skips into one seek', async () => {
    vi.useFakeTimers();
    useTvBar.setState({ device: { id: 'tv1', name: 'Living Room' }, now: now({ state: 'paused' }), at: Date.now() });
    tvControl.mockResolvedValue(now({ state: 'loading', position: 630 }));
    skip(10);
    skip(10);
    skip(10);
    expect(useTvBar.getState().skipTo).toBe(630);
    expect(tvControl).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(SKIP_GATHER);
    expect(tvControl).toHaveBeenCalledTimes(1);
    expect(tvControl).toHaveBeenCalledWith('tv1', { action: 'seek', position: 630 });
    expect(useTvBar.getState().skipTo).toBeNull();
  });

  it('pauses with the position it shows and keeps the answer over an older look', async () => {
    useTvBar.setState({ device: { id: 'tv1', name: 'Living Room' }, now: now(), at: Date.now() });
    let answer: (n: TvNow) => void = () => undefined;
    tvControl.mockReturnValue(new Promise<TvNow>((r) => (answer = r)));
    togglePlay();
    expect(useTvBar.getState().now?.state).toBe('paused');
    tvs.mockResolvedValueOnce({ devices: [device('tv1', now())] });
    await lookAtTvs();
    expect(useTvBar.getState().now?.state).toBe('paused');
    answer(now({ state: 'paused', position: 601 }));
    await vi.waitFor(() => expect(useTvBar.getState().now?.position).toBe(601));
    expect(tvControl.mock.calls[0][1]).toEqual({ action: 'pause' });
  });

  it('stop puts the bar away at once', async () => {
    useTvBar.setState({ device: { id: 'tv1', name: 'Living Room' }, now: now(), at: Date.now() });
    tvControl.mockResolvedValue(now({ state: 'stopped' }));
    tvs.mockResolvedValue({ devices: [device('tv1', null)] });
    stopTv();
    expect(useTvBar.getState().now).toBeNull();
    await vi.waitFor(() => expect(tvs).toHaveBeenCalled());
    expect(tvControl).toHaveBeenCalledWith('tv1', { action: 'stop' });
  });
});
