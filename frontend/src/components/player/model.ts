/**
 * @file model.ts
 * @description The player's pure rules, kept apart so they are tested without a browser: media time versus stream
 * time (a remux session starts at `start_at`), whether a seek stays in the stream or needs a new plan, the resume
 * offer, chapter ticks (Go durations in nanoseconds), subtitle URLs shifted for a session, links that open the file
 * in VLC or Infuse, the device name progress is saved with, which HLS engine to use, and when "Up next" shows.
 * Used by: controller.ts and the player components; model.test.ts.
 */
import type { Chapter, ClientCaps, PlayPlan, SubtitleTrack } from '@/api/types';

/** Resume is offered past this many seconds. */
export const RESUME_MIN = 60;
/** "Up next" shows in the last this many seconds. */
export const UP_NEXT_WINDOW = 30;
/** Seconds the up next card counts down. */
export const UP_NEXT_COUNTDOWN = 12;
export const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2] as const;

export type SubtitleSize = 's' | 'm' | 'l' | 'xl';
export const SUBTITLE_SIZES: { id: SubtitleSize; label: string }[] = [
  { id: 's', label: 'Small' },
  { id: 'm', label: 'Medium' },
  { id: 'l', label: 'Large' },
  { id: 'xl', label: 'Extra large' },
];

export function isSubtitleSize(v: unknown): v is SubtitleSize {
  return v === 's' || v === 'm' || v === 'l' || v === 'xl';
}

export const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

/** Whether to ask "Resume from 31:42 / Start over": a saved position past a minute, not in the credits, no ?t= given. */
export function offerResume(resume: number, duration: number, explicitStart: number | undefined): boolean {
  if (explicitStart !== undefined) return false;
  if (!(resume > RESUME_MIN)) return false;
  return !(duration > 0 && resume >= duration - UP_NEXT_WINDOW);
}

export interface Tick {
  at: number; // 0..1 along the scrubber
  start: number; // seconds
  title: string;
}

/** Chapter starts as scrubber ticks; the first chapter (at 0) and anything past the end are left out. */
export function chapterTicks(chapters: Chapter[] | null | undefined, duration: number): Tick[] {
  if (!chapters?.length || !(duration > 0)) return [];
  return chapters
    .map((c) => ({ start: c.Start / 1e9, title: c.Title }))
    .filter((c) => c.start >= 1 && c.start < duration - 1)
    .map((c) => ({ ...c, at: c.start / duration }));
}

/** The chapter title at a media time ('' when there are none). */
export function chapterAt(chapters: Chapter[] | null | undefined, t: number): string {
  if (!chapters?.length) return '';
  const ns = t * 1e9;
  const hit = chapters.find((c) => ns >= c.Start && ns < c.End);
  return hit?.Title ?? '';
}

export function withQuery(url: string, key: string, value: string): string {
  return `${url}${url.includes('?') ? '&' : '?'}${encodeURIComponent(key)}=${encodeURIComponent(value)}`;
}

/** A subtitle's URL for a stream that starts at startAt (the server shifts the cues by -offset). */
export function subtitleSrc(track: SubtitleTrack, startAt: number): string {
  return startAt > 0 ? withQuery(track.url, 'offset', String(startAt)) : track.url;
}

/**
 * Why a Chromecast cannot fetch media from this page's address, or null. The receiver loads the signed URL itself,
 * so an address that only means "this computer" (localhost, 127.x, ::1) points at the TV, not at Reel.
 */
export function castUnreachable(origin: string): string | null {
  let host: string;
  try {
    host = new URL(origin).hostname.toLowerCase();
  } catch {
    return null;
  }
  const loopback = host === 'localhost' || host.endsWith('.localhost') || host === '0.0.0.0' || host === '[::1]' || host === '::1' || /^127\./.test(host);
  if (!loopback) return null;
  return 'The Chromecast cannot reach Reel at this address, because it means this computer to the TV. Open Reel by its network address (for example http://192.168.1.20:3014) or its domain name, then cast again.';
}

/**
 * The length of the stream the receiver gets. A remux session starts at `start_at`, so its playlist is shorter than
 * the file; telling the receiver the file's length would put its own progress bar and end-of-media past the real end.
 */
export function castStreamDuration(duration: number, startAt: number): number {
  return Math.max(0, duration - Math.max(0, startAt));
}

export function absolute(url: string, origin: string): string {
  if (!url) return '';
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(url)) return url;
  return `${origin.replace(/\/$/, '')}/${url.replace(/^\//, '')}`;
}

export const vlcLink = (absoluteUrl: string) => `vlc://${absoluteUrl}`;
export const infuseLink = (absoluteUrl: string) => `infuse://x-callback-url/play?url=${encodeURIComponent(absoluteUrl)}`;

/** "Chrome on Mac", "Safari on iPhone": the device progress is saved with. */
export function deviceName(ua: string, touchPoints = 0): string {
  let browser = 'Browser';
  if (/Edg(e|A|iOS)?\//.test(ua)) browser = 'Edge';
  else if (/OPR\/|Opera/.test(ua)) browser = 'Opera';
  else if (/Firefox\/|FxiOS/.test(ua)) browser = 'Firefox';
  else if (/SamsungBrowser/.test(ua)) browser = 'Samsung Internet';
  else if (/Chrome\/|CriOS/.test(ua)) browser = 'Chrome';
  else if (/Safari\//.test(ua)) browser = 'Safari';
  let os = '';
  if (/iPhone|iPod/.test(ua)) os = 'iPhone';
  else if (/iPad/.test(ua) || (/Macintosh/.test(ua) && touchPoints > 1)) os = 'iPad';
  else if (/Android/.test(ua)) os = /Mobile/.test(ua) ? 'Android phone' : 'Android';
  else if (/CrOS/.test(ua)) os = 'ChromeOS';
  else if (/Macintosh|Mac OS X/.test(ua)) os = 'Mac';
  else if (/Windows/.test(ua)) os = 'Windows';
  else if (/Linux/.test(ua)) os = 'Linux';
  return os ? `${browser} on ${os}` : browser;
}

export type Engine = 'none' | 'file' | 'native' | 'hlsjs';

/**
 * How a plan reaches the <video>: a file URL as is, HLS natively (Safari and iOS: AirPlay and the lock screen get a
 * real URL), or HLS through hls.js (everything else, also browsers that answer "maybe" for HLS but play it badly).
 */
export function chooseEngine(plan: Pick<PlayPlan, 'method' | 'hls'>, caps: Pick<ClientCaps, 'NativeHLS' | 'MSE'>, apple: boolean): Engine {
  if (plan.method === 'unplayable') return 'none';
  if (!plan.hls && plan.method === 'direct') return 'file';
  if (caps.NativeHLS && (apple || !caps.MSE)) return 'native';
  if (caps.MSE) return 'hlsjs';
  return caps.NativeHLS ? 'native' : 'none';
}

/**
 * The address the <video> gets. Native HLS (Safari) takes the master playlist, which lists the subtitles inside the
 * stream: an Apple TV fetches that same address over AirPlay and can only show subtitles it finds there. hls.js and
 * files keep the plain address (the page draws the subtitles itself).
 */
export function streamUrl(plan: Pick<PlayPlan, 'url' | 'master_url'>, engine: Engine): string {
  return engine === 'native' && plan.master_url ? plan.master_url : plan.url;
}

/** The in-stream name of the chosen subtitle (what the TV must show while AirPlay is on), or null. */
export function inStreamSubtitle(tracks: SubtitleTrack[], id: string | null): string | null {
  return (id && tracks.find((t) => t.id === id)?.hls_name) || null;
}

export type SeekPlan = { kind: 'local'; streamTime: number } | { kind: 'replan'; start: number };

/**
 * Where a seek to media time t goes. Direct play seeks anywhere. A remux stream holds start_at..start_at+available:
 * inside it the player seeks; before it, or past what ffmpeg has written, a new plan starts a session at t.
 */
export function planSeek(t: number, plan: Pick<PlayPlan, 'method' | 'start_at'>, available: number): SeekPlan {
  if (plan.method !== 'remux') return { kind: 'local', streamTime: Math.max(0, t) };
  const s = t - plan.start_at;
  if (s >= 0 && s <= available + 1) return { kind: 'local', streamTime: s };
  return { kind: 'replan', start: Math.max(0, t) };
}

/** Whether "Up next" shows: an episode follows and the last 30 s are playing (or it ended). */
export function upNextDue(time: number, duration: number, ended: boolean, hasNext: boolean): boolean {
  if (!hasNext) return false;
  if (ended) return true;
  return duration > UP_NEXT_WINDOW * 2 && time >= duration - UP_NEXT_WINDOW;
}

/** The preference `player.autoplay_next`: on unless it is explicitly off. */
export function autoplayNext(pref: unknown): boolean {
  return !(pref === false || pref === 'false' || pref === 0 || pref === '0' || pref === 'off');
}

/** The subtitle track selected when playback starts: the server's default, else none. */
export function defaultSubtitle(tracks: SubtitleTrack[] | null | undefined): string | null {
  return tracks?.find((t) => t.default)?.id ?? null;
}

/** The `c` key: off when one shows; else the last one chosen, the default, or the first. */
export function toggledSubtitle(current: string | null, last: string | null, tracks: SubtitleTrack[]): string | null {
  if (current) return null;
  const has = (id: string | null) => id !== null && tracks.some((t) => t.id === id);
  if (has(last)) return last;
  const def = defaultSubtitle(tracks);
  if (def) return def;
  return tracks.find((t) => !t.forced)?.id ?? tracks[0]?.id ?? null;
}

/** TimeRanges (stream time) as media-time pairs. */
export function mediaRanges(ranges: { length: number; start(i: number): number; end(i: number): number } | null | undefined, offset: number): [number, number][] {
  const out: [number, number][] = [];
  if (!ranges) return out;
  for (let i = 0; i < ranges.length; i++) out.push([ranges.start(i) + offset, ranges.end(i) + offset]);
  return out;
}

/** "Plays as is", "Repackaged as HLS": the tag of the info panel. */
export function methodLabel(method: PlayPlan['method'], audioConvert = false): string {
  if (method === 'direct') return 'Plays as is';
  if (method === 'remux') return audioConvert ? 'Repackaged, audio converted to AAC' : 'Repackaged, not re-encoded';
  return 'Can’t play here';
}

export function engineLabel(engine: Engine, plan: Pick<PlayPlan, 'mime' | 'url'> | null): string {
  if (engine === 'file') {
    const ext = plan?.url.match(/\.([a-z0-9]+)(?:$|\?)/i)?.[1]?.toUpperCase();
    return ext ? `File (${ext})` : 'File';
  }
  if (engine === 'native') return 'HLS (fMP4), the browser’s own player';
  if (engine === 'hlsjs') return 'HLS (fMP4) through hls.js';
  return '—';
}
