/**
 * @file caps.ts
 * @description What this browser can decode, as the server's play planner asks for it (ClientCaps), and the fixed
 * caps of a Chromecast. Rules: codecs are tested with real codec strings through MediaSource.isTypeSupported (what
 * hls.js will need) or a "probably" from video.canPlayType (what a plain <video src> needs); names are the server's
 * (h264, hevc, av1, vp9; aac, mp3, opus, flac, ac3, eac3, vorbis, alac). MP4 is always listed, WebM when the browser
 * says so, Matroska never: browsers play some MKV files and fail on others, so MKV is repackaged as HLS instead.
 * The audio list decides, per track, copy or convert: a codec listed here is copied into HLS (when fMP4 carries it); any other
 * (DTS, TrueHD, E-AC-3 on most non-Safari browsers, ...) is converted to AAC by the server, so "aac" must be listed truthfully
 * and the server never needs to be told what cannot play. The pure part (`capsFrom`) takes a probe so tests can describe any browser.
 * Used by: controller.ts (planning) and caps.test.ts.
 */
import type { ClientCaps } from '@/api/types';

export interface CapsProbe {
  /** HTMLMediaElement.canPlayType: '', 'maybe' or 'probably'. */
  canPlayType: (type: string) => string;
  /** MediaSource.isTypeSupported (false when the browser has no MSE). */
  isTypeSupported: (type: string) => boolean;
  /** matchMedia('(dynamic-range: high)'). */
  hdr: boolean;
  /** hls.js can run here (Hls.isSupported()). */
  mse: boolean;
}

/** The codec strings tested for each server codec name; any one that plays counts. */
export const VIDEO_TESTS: Record<string, string[]> = {
  h264: ['video/mp4; codecs="avc1.640028"', 'video/mp4; codecs="avc1.4d401f"'],
  hevc: ['video/mp4; codecs="hvc1.1.6.L120.90"', 'video/mp4; codecs="hev1.1.6.L120.90"'],
  av1: ['video/mp4; codecs="av01.0.08M.08"'],
  vp9: ['video/mp4; codecs="vp09.00.10.08"', 'video/webm; codecs="vp09.00.10.08"', 'video/webm; codecs="vp9"'],
};

export const AUDIO_TESTS: Record<string, string[]> = {
  aac: ['audio/mp4; codecs="mp4a.40.2"'],
  mp3: ['audio/mp4; codecs="mp4a.6B"', 'audio/mp4; codecs="mp4a.69"', 'audio/mpeg'],
  opus: ['audio/mp4; codecs="opus"', 'audio/webm; codecs="opus"'],
  flac: ['audio/mp4; codecs="flac"', 'audio/flac'],
  ac3: ['audio/mp4; codecs="ac-3"'],
  eac3: ['audio/mp4; codecs="ec-3"'],
  vorbis: ['audio/webm; codecs="vorbis"'],
  alac: ['audio/mp4; codecs="alac"'],
};

const HLS_TYPE = 'application/vnd.apple.mpegurl';

/** A type plays when MSE accepts it, or canPlayType is sure ("probably"); a type without codecs only needs "maybe". */
export function plays(p: CapsProbe, type: string): boolean {
  try {
    if (p.isTypeSupported(type)) return true;
  } catch {
    /* a browser that throws on an unknown type: ask canPlayType */
  }
  const answer = p.canPlayType(type);
  return answer === 'probably' || (answer === 'maybe' && !type.includes('codecs='));
}

export function capsFrom(p: CapsProbe): ClientCaps {
  const pick = (tests: Record<string, string[]>) => Object.keys(tests).filter((name) => tests[name].some((t) => plays(p, t)));
  const nativeHLS = p.canPlayType(HLS_TYPE) !== '';
  const containers = ['mp4'];
  if (p.canPlayType('video/webm') !== '') containers.push('webm');
  if (nativeHLS || p.mse) containers.push('hls');
  return {
    Containers: containers,
    Video: pick(VIDEO_TESTS),
    Audio: pick(AUDIO_TESTS),
    HDR: p.hdr,
    NativeHLS: nativeHLS,
    MSE: p.mse,
    Cast: false,
  };
}

/**
 * Google's Default Media Receiver: MP4 or HLS, H.264 (and HEVC on Chromecast with Google TV / Ultra), and the audio
 * codecs it passes through or decodes. The receiver plays what it can; HEVC on an older Chromecast fails there, not here.
 */
export const CAST_CAPS: ClientCaps = {
  Containers: ['mp4', 'hls'],
  Video: ['h264', 'hevc'],
  Audio: ['aac', 'mp3', 'opus', 'flac', 'ac3', 'eac3'],
  HDR: false,
  NativeHLS: true,
  MSE: false,
  Cast: true,
};

interface MediaSourceLike {
  isTypeSupported?: (type: string) => boolean;
}

let detected: Promise<ClientCaps> | null = null;

/** This browser's caps (computed once per page; hls.js is loaded here because its isSupported decides MSE). */
export function detectCaps(): Promise<ClientCaps> {
  if (detected) return detected;
  detected = (async () => {
    const video = document.createElement('video');
    const w = window as unknown as { MediaSource?: MediaSourceLike; ManagedMediaSource?: MediaSourceLike };
    const source = w.MediaSource ?? w.ManagedMediaSource;
    let mse: boolean;
    try {
      const { default: Hls } = await import('hls.js/light');
      mse = Hls.isSupported();
    } catch {
      mse = false;
    }
    return capsFrom({
      canPlayType: (t) => video.canPlayType(t),
      isTypeSupported: (t) => Boolean(source?.isTypeSupported?.(t)),
      hdr: typeof window.matchMedia === 'function' && window.matchMedia('(dynamic-range: high)').matches,
      mse,
    });
  })();
  return detected;
}
