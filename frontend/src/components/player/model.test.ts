/**
 * @file model.test.ts
 * @description The player's pure rules: resume offer, seeks inside or outside a remux session, chapter ticks,
 * subtitle offsets, VLC/Infuse links, device names, engine choice, up next and the subtitle toggle.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import type { SubtitleTrack } from '@/api/types';
import {
  absolute,
  autoplayNext,
  castStreamDuration,
  castUnreachable,
  chapterAt,
  chapterTicks,
  chooseEngine,
  defaultSubtitle,
  deviceName,
  engineLabel,
  infuseLink,
  methodLabel,
  mediaRanges,
  offerResume,
  planSeek,
  subtitleSrc,
  toggledSubtitle,
  upNextDue,
  vlcLink,
  inStreamSubtitle,
  streamUrl,
} from './model';

const track = (id: string, extra: Partial<SubtitleTrack> = {}): SubtitleTrack => ({
  id,
  label: id,
  language: 'nl',
  forced: false,
  hi: false,
  url: `/stream/sub/tok/f1/${id}.vtt`,
  default: false,
  ...extra,
});

describe('offerResume', () => {
  it('offers past a minute, not near the end, not when ?t= is given', () => {
    expect(offerResume(1902, 3130, undefined)).toBe(true);
    expect(offerResume(60, 3130, undefined)).toBe(false);
    expect(offerResume(3110, 3130, undefined)).toBe(false);
    expect(offerResume(1902, 3130, 0)).toBe(false);
    expect(offerResume(1902, 0, undefined)).toBe(true);
  });
});

describe('planSeek', () => {
  it('seeks anywhere in a direct file', () => {
    expect(planSeek(500, { method: 'direct', start_at: 0 }, 0)).toEqual({ kind: 'local', streamTime: 500 });
  });

  it('stays in a remux session inside what is written, re-plans outside it', () => {
    const plan = { method: 'remux' as const, start_at: 1830 };
    expect(planSeek(1900, plan, 600)).toEqual({ kind: 'local', streamTime: 70 });
    expect(planSeek(1800, plan, 600)).toEqual({ kind: 'replan', start: 1800 });
    expect(planSeek(3000, plan, 600)).toEqual({ kind: 'replan', start: 3000 });
  });
});

describe('chapters', () => {
  const chapters = [
    { Start: 0, End: 90e9, Title: 'Intro' },
    { Start: 90e9, End: 2000e9, Title: 'Story' },
    { Start: 2000e9, End: 2100e9, Title: 'Credits' },
  ];

  it('makes ticks from nanoseconds, skipping the first', () => {
    expect(chapterTicks(chapters, 2100)).toEqual([
      { start: 90, title: 'Story', at: 90 / 2100 },
      { start: 2000, title: 'Credits', at: 2000 / 2100 },
    ]);
    expect(chapterTicks([], 2100)).toEqual([]);
    expect(chapterTicks(chapters, 0)).toEqual([]);
  });

  it('names the chapter at a time', () => {
    expect(chapterAt(chapters, 30)).toBe('Intro');
    expect(chapterAt(chapters, 2050)).toBe('Credits');
    expect(chapterAt(null, 10)).toBe('');
  });
});

describe('links', () => {
  it('shifts subtitles for a session started part-way', () => {
    expect(subtitleSrc(track('s0'), 0)).toBe('/stream/sub/tok/f1/s0.vtt');
    expect(subtitleSrc(track('s0'), 1830)).toBe('/stream/sub/tok/f1/s0.vtt?offset=1830');
  });

  it('builds absolute, VLC and Infuse links', () => {
    const abs = absolute('/stream/file/tok/f1/video.mkv', 'https://reel.example.nl/');
    expect(abs).toBe('https://reel.example.nl/stream/file/tok/f1/video.mkv');
    expect(absolute('https://x.nl/a', 'https://reel.example.nl')).toBe('https://x.nl/a');
    expect(vlcLink(abs)).toBe('vlc://https://reel.example.nl/stream/file/tok/f1/video.mkv');
    expect(infuseLink(abs)).toBe('infuse://x-callback-url/play?url=https%3A%2F%2Freel.example.nl%2Fstream%2Ffile%2Ftok%2Ff1%2Fvideo.mkv');
  });
});

describe('deviceName', () => {
  it('names common browsers', () => {
    expect(deviceName('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36')).toBe('Chrome on Mac');
    expect(deviceName('Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1')).toBe('Safari on iPhone');
    expect(deviceName('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15', 5)).toBe('Safari on iPad');
    expect(deviceName('Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0')).toBe('Firefox on Windows');
    expect(deviceName('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Edg/131.0')).toBe('Edge on Windows');
    expect(deviceName('Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36')).toBe('Chrome on Android phone');
  });
});

describe('chooseEngine', () => {
  const chrome = { NativeHLS: false, MSE: true };
  const safari = { NativeHLS: true, MSE: true };
  const oldIphone = { NativeHLS: true, MSE: false };

  it('plays files as files and HLS natively on Apple, through hls.js elsewhere', () => {
    expect(chooseEngine({ method: 'direct', hls: false }, chrome, false)).toBe('file');
    expect(chooseEngine({ method: 'remux', hls: true }, chrome, false)).toBe('hlsjs');
    expect(chooseEngine({ method: 'remux', hls: true }, safari, true)).toBe('native');
    expect(chooseEngine({ method: 'remux', hls: true }, { NativeHLS: true, MSE: true }, false)).toBe('hlsjs');
    expect(chooseEngine({ method: 'remux', hls: true }, oldIphone, false)).toBe('native');
    expect(chooseEngine({ method: 'unplayable', hls: false }, chrome, false)).toBe('none');
  });

  it('labels the engine', () => {
    expect(engineLabel('file', { mime: 'video/mp4', url: '/stream/file/t/f/video.mp4' })).toBe('File (MP4)');
    expect(engineLabel('hlsjs', null)).toContain('hls.js');
  });
});

describe('methodLabel', () => {
  it('says when the audio is converted and the picture is not', () => {
    expect(methodLabel('remux')).toBe('Repackaged, not re-encoded');
    expect(methodLabel('remux', true)).toBe('Repackaged, audio converted to AAC');
    expect(methodLabel('direct', false)).toBe('Plays as is');
  });
});

describe('up next', () => {
  it('shows in the last 30 s or when ended, only with a next episode', () => {
    expect(upNextDue(3105, 3130, false, true)).toBe(true);
    expect(upNextDue(3000, 3130, false, true)).toBe(false);
    expect(upNextDue(10, 3130, true, true)).toBe(true);
    expect(upNextDue(3125, 3130, true, false)).toBe(false);
  });

  it('autoplays unless switched off explicitly', () => {
    expect(autoplayNext(undefined)).toBe(true);
    expect(autoplayNext(true)).toBe(true);
    expect(autoplayNext(false)).toBe(false);
    expect(autoplayNext('false')).toBe(false);
  });
});

describe('subtitles', () => {
  const tracks = [track('s0', { forced: true }), track('s1'), track('e3', { default: true })];

  it('starts with the default', () => {
    expect(defaultSubtitle(tracks)).toBe('e3');
    expect(defaultSubtitle([track('s0')])).toBeNull();
  });

  it('toggles off, then back to the last choice, the default or the first full track', () => {
    expect(toggledSubtitle('s1', null, tracks)).toBeNull();
    expect(toggledSubtitle(null, 's1', tracks)).toBe('s1');
    expect(toggledSubtitle(null, 'gone', tracks)).toBe('e3');
    expect(toggledSubtitle(null, null, [track('s0', { forced: true }), track('s1')])).toBe('s1');
    expect(toggledSubtitle(null, null, [])).toBeNull();
  });
});

describe('mediaRanges', () => {
  it('adds the session offset', () => {
    const r = { length: 2, start: (i: number) => [0, 100][i], end: (i: number) => [50, 160][i] };
    expect(mediaRanges(r, 1830)).toEqual([
      [1830, 1880],
      [1930, 1990],
    ]);
    expect(mediaRanges(null, 0)).toEqual([]);
  });
});

describe('casting', () => {
  it('refuses an address that means this computer, allows a network one', () => {
    expect(castUnreachable('http://localhost:3004')).toMatch(/network address/);
    expect(castUnreachable('http://127.0.0.1:3014')).not.toBeNull();
    expect(castUnreachable('http://[::1]:3014')).not.toBeNull();
    expect(castUnreachable('http://192.168.1.20:3014')).toBeNull();
    expect(castUnreachable('https://reel.example.org')).toBeNull();
    expect(castUnreachable('not a url')).toBeNull();
  });

  it('gives the receiver the stream length, not the file length, for a session that starts late', () => {
    expect(castStreamDuration(7200, 1830)).toBe(5370);
    expect(castStreamDuration(7200, 0)).toBe(7200);
    expect(castStreamDuration(100, 500)).toBe(0);
  });
});

describe('streams for AirPlay', () => {
  const plan = { url: '/stream/hls/t/s/index.m3u8', master_url: '/stream/hls/t/s/master.m3u8' };
  it('gives native HLS the master playlist and everything else the plain stream', () => {
    expect(streamUrl(plan, 'native')).toBe(plan.master_url);
    expect(streamUrl(plan, 'hlsjs')).toBe(plan.url);
    expect(streamUrl({ url: '/stream/file/t/f/a.mp4', master_url: '' }, 'native')).toBe('/stream/file/t/f/a.mp4');
  });
  it('finds the chosen subtitle by its name in the stream', () => {
    const tracks = [
      { id: 'e6', hls_name: 'English (in file)' },
      { id: 'p1f', label: 'A preview' },
    ] as SubtitleTrack[];
    expect(inStreamSubtitle(tracks, 'e6')).toBe('English (in file)');
    expect(inStreamSubtitle(tracks, 'p1f')).toBeNull();
    expect(inStreamSubtitle(tracks, null)).toBeNull();
  });
});
