/**
 * @file PlayerScreen.test.tsx
 * @description A smoke test of the player screen in jsdom (no media playback there): it asks for a plan with the
 * browser's caps and the episode, offers to resume a saved position, and shows a file it can't play with its reason
 * and the VLC, Infuse and copy actions; a paired TV already playing the file is joined before anything plays here.
 * Used by: vitest.
 */
import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlayPlan } from '@/api/types';
import { useAuth } from '@/stores/auth';

const play = vi.fn();
const tvs = vi.fn(() => Promise.resolve({ devices: [] as unknown[] }));

vi.mock('@/api/reel', () => ({
  reel: {
    play: (...args: unknown[]) => play(...args),
    tvs: () => tvs(),
    ping: vi.fn(() => Promise.resolve()),
    closeSession: vi.fn(() => Promise.resolve()),
    progress: vi.fn(() => Promise.resolve()),
  },
}));

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
  Navigate: () => null,
}));

const { PlayerScreen } = await import('./PlayerScreen');

function plan(extra: Partial<PlayPlan> = {}): PlayPlan {
  return {
    method: 'direct',
    reason: 'Plays as is.',
    url: '/stream/file/tok/f1/video.mp4',
    hls: false,
    mime: 'video/mp4',
    session_id: '',
    start_at: 0,
    duration: 3130,
    video: 'H264 1080p',
    audio: [{ stream: 1, label: 'English AAC stereo', language: 'en', playable: true, selected: true }],
    subtitles: [],
    summary: 'MP4 · H.264 1080p · AAC stereo',
    chapters: [],
    resume: 0,
    item: { title_id: 't1', episode_id: 'e7', file_id: 'f1', kind: 'series', title: 'Severance', subtitle: 'S2 E7 · Chikhai Bardo', backdrop: '', poster: '', logo: '', still: '' },
    next: null,
    download: '/stream/file/tok/f1/video.mp4',
    audio_convert: false,
    ...extra,
  };
}

beforeEach(() => {
  useAuth.setState({ checked: true, me: { person: { id: 'p1', name: 'Sam', email: 's@x.nl', admin: false, owner: false, last_login_at: '' }, preferences: {} } });
});

afterEach(() => {
  play.mockReset();
  tvs.mockReset();
  tvs.mockImplementation(() => Promise.resolve({ devices: [] }));
});

describe('PlayerScreen', () => {
  it('plans with the browser caps and offers to resume', async () => {
    play.mockResolvedValue(plan({ resume: 1902 }));
    await act(async () => {
      render(<PlayerScreen fileId="f1" episodeId="e7" />);
    });
    expect(await screen.findByRole('button', { name: /Resume from 31:42/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Start over/ })).toBeTruthy();
    expect(screen.getByText('Severance')).toBeTruthy();
    const [fileId, body] = play.mock.calls[0] as [string, { caps: { Containers: string[]; Cast: boolean }; episode_id?: string }];
    expect(fileId).toBe('f1');
    expect(body.episode_id).toBe('e7');
    expect(body.caps.Containers).toContain('mp4');
    expect(body.caps.Containers).not.toContain('mkv');
    expect(body.caps.Cast).toBe(false);
  });

  it('explains a file it cannot play and offers VLC, Infuse and the link', async () => {
    play.mockResolvedValue(plan({ method: 'unplayable', url: '', reason: 'This browser can’t play HEVC Main 10 video and Reel doesn’t convert video. Open it in VLC or Infuse.' }));
    await act(async () => {
      render(<PlayerScreen fileId="f1" />);
    });
    expect(await screen.findByText(/can’t play HEVC Main 10/)).toBeTruthy();
    const vlc = screen.getByRole('link', { name: /Open in VLC/ });
    expect(vlc.getAttribute('href')).toBe(`vlc://${window.location.origin}/stream/file/tok/f1/video.mp4`);
    expect(screen.getByRole('link', { name: /Open in Infuse/ }).getAttribute('href')).toContain('infuse://x-callback-url/play?url=');
    expect(screen.getByRole('button', { name: /Copy link/ })).toBeTruthy();
  });

  it('says what went wrong when there is no plan', async () => {
    play.mockRejectedValue(new Error('The file is no longer on disk. Rescan the title or search for it again.'));
    await act(async () => {
      render(<PlayerScreen fileId="f1" />);
    });
    expect(await screen.findByText(/no longer on disk/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
  });

  it('joins a TV that already plays the file instead of offering to resume here', async () => {
    const p = plan({ resume: 1902 });
    play.mockResolvedValue(p);
    const now = { device_id: 'tv1', device: 'Living Room', state: 'playing', position: 1910, duration: 3130, error: '', file_id: 'f1', episode_id: 'e7', item: p.item, next: null, subtitle: '', subtitles: [], audio: p.audio, summary: '', by: '', by_id: '', version: 1 };
    tvs.mockImplementation(() => Promise.resolve({ devices: [{ id: 'tv1', name: 'Living Room', model: '', address: '', now }] }));
    await act(async () => {
      render(<PlayerScreen fileId="f1" episodeId="e7" />);
    });
    expect(await screen.findByText('Severance')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Resume from/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Stop playing on Living Room' })).toBeTruthy();
  });
});
