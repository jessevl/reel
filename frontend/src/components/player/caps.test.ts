/**
 * @file caps.test.ts
 * @description Capability detection against described browsers: Chrome on a Mac, Safari on an iPhone without MSE,
 * Firefox, and a browser that only answers "maybe".
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { CAST_CAPS, capsFrom, plays, type CapsProbe } from './caps';

function probe(opts: { mse?: string[]; canPlay?: Record<string, string>; hdr?: boolean; hlsjs?: boolean }): CapsProbe {
  return {
    isTypeSupported: (t) => (opts.mse ?? []).includes(t),
    canPlayType: (t) => opts.canPlay?.[t] ?? '',
    hdr: opts.hdr ?? false,
    mse: opts.hlsjs ?? false,
  };
}

describe('plays', () => {
  it('trusts MSE, a "probably", and a "maybe" only for a type without codecs', () => {
    const p = probe({ mse: ['a; codecs="x"'], canPlay: { 'b; codecs="y"': 'probably', 'c; codecs="z"': 'maybe', 'audio/mpeg': 'maybe' } });
    expect(plays(p, 'a; codecs="x"')).toBe(true);
    expect(plays(p, 'b; codecs="y"')).toBe(true);
    expect(plays(p, 'c; codecs="z"')).toBe(false);
    expect(plays(p, 'audio/mpeg')).toBe(true);
  });

  it('treats a throwing isTypeSupported as no', () => {
    const p: CapsProbe = { ...probe({}), isTypeSupported: () => { throw new Error('nope'); } };
    expect(plays(p, 'video/mp4')).toBe(false);
  });
});

describe('capsFrom', () => {
  it('describes Chrome on a Mac: MSE, H.264, VP9, AV1, AAC, Opus, FLAC, WebM, no Matroska', () => {
    const caps = capsFrom(
      probe({
        hlsjs: true,
        mse: [
          'video/mp4; codecs="avc1.640028"',
          'video/mp4; codecs="av01.0.08M.08"',
          'video/mp4; codecs="vp09.00.10.08"',
          'audio/mp4; codecs="mp4a.40.2"',
          'audio/mp4; codecs="opus"',
          'audio/mp4; codecs="flac"',
          'audio/mp4; codecs="mp4a.69"',
        ],
        canPlay: { 'video/webm': 'maybe', 'audio/webm; codecs="vorbis"': 'probably' },
      }),
    );
    expect(caps.Containers).toEqual(['mp4', 'webm', 'hls']);
    expect(caps.Containers).not.toContain('mkv');
    expect(caps.Video).toEqual(['h264', 'av1', 'vp9']);
    expect(caps.Audio).toEqual(['aac', 'mp3', 'opus', 'flac', 'vorbis']);
    expect(caps).toMatchObject({ MSE: true, NativeHLS: false, HDR: false, Cast: false });
  });

  it('describes Safari on an iPhone: native HLS, HEVC, AC-3 and E-AC-3, HDR, no MSE', () => {
    const caps = capsFrom(
      probe({
        hdr: true,
        canPlay: {
          'application/vnd.apple.mpegurl': 'maybe',
          'video/mp4; codecs="avc1.640028"': 'probably',
          'video/mp4; codecs="hvc1.1.6.L120.90"': 'probably',
          'audio/mp4; codecs="mp4a.40.2"': 'probably',
          'audio/mp4; codecs="ac-3"': 'probably',
          'audio/mp4; codecs="ec-3"': 'probably',
          'audio/mpeg': 'maybe',
        },
      }),
    );
    expect(caps.Containers).toEqual(['mp4', 'hls']);
    expect(caps.Video).toEqual(['h264', 'hevc']);
    expect(caps.Audio).toEqual(['aac', 'mp3', 'ac3', 'eac3']);
    expect(caps).toMatchObject({ MSE: false, NativeHLS: true, HDR: true });
  });

  it('lists HEVC when only hev1 is accepted, and nothing from vague answers', () => {
    const caps = capsFrom(probe({ mse: ['video/mp4; codecs="hev1.1.6.L120.90"'], canPlay: { 'video/mp4; codecs="avc1.640028"': 'maybe' } }));
    expect(caps.Video).toEqual(['hevc']);
    expect(caps.Containers).toEqual(['mp4']);
  });
});

describe('CAST_CAPS', () => {
  it('plans for the Default Media Receiver', () => {
    expect(CAST_CAPS.Cast).toBe(true);
    expect(CAST_CAPS.Containers).toEqual(['mp4', 'hls']);
    expect(CAST_CAPS.Video).toEqual(['h264', 'hevc']);
    expect(CAST_CAPS.Audio).toEqual(['aac', 'mp3', 'opus', 'flac', 'ac3', 'eac3']);
  });
});
