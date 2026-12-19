/**
 * @file cast-sdk.ts
 * @description The few parts of Google's Cast Web Sender SDK (CAF) the player uses, typed by hand, and loading it on
 * demand. Rules: the script is added once, only in browsers that can cast (Chrome-based, not iOS, where it would
 * only report "unavailable"); nothing here throws when the SDK is missing or blocked: `loadCastSdk` answers null.
 * Types cover only what cast.ts calls; extend them next to the call that needs more.
 * Used by: cast.ts.
 */

export const CAST_SDK_URL = 'https://www.gstatic.com/cv/js/sender/v1/cast_sender.js?loadCastFramework=1';
/** Google's Default Media Receiver. */
export const DEFAULT_RECEIVER = 'CC1AD845';

export interface CastImage {
  url: string;
}

export interface GenericMediaMetadata {
  title?: string;
  subtitle?: string;
  images?: CastImage[];
}

export interface CastTrack {
  trackContentId: string;
  trackContentType: string;
  subtype: string;
  name: string;
  language: string;
}

export interface TextTrackStyle {
  backgroundColor?: string;
  foregroundColor?: string;
  edgeType?: string;
  fontScale?: number;
}

export interface MediaInfo {
  contentId: string;
  contentType: string;
  streamType: string;
  duration?: number | null;
  metadata: GenericMediaMetadata | null;
  tracks: CastTrack[] | null;
  textTrackStyle?: TextTrackStyle | null;
  hlsSegmentFormat?: string;
  hlsVideoSegmentFormat?: string;
}

export interface LoadRequest {
  currentTime: number;
  autoplay: boolean;
  activeTrackIds: number[];
}

export interface EditTracksInfoRequest {
  activeTrackIds: number[];
}

export interface CastMediaSession {
  editTracksInfo(request: EditTracksInfoRequest, ok: () => void, fail: (err: unknown) => void): void;
  idleReason?: string | null;
}

export interface CastSession {
  getCastDevice(): { friendlyName: string };
  loadMedia(request: LoadRequest): Promise<unknown>;
  getMediaSession(): CastMediaSession | null;
}

export interface CastStateEvent {
  castState: string;
}

export interface SessionStateEvent {
  sessionState: string;
}

export interface CastContext {
  setOptions(options: { receiverApplicationId: string; autoJoinPolicy: string; resumeSavedSession?: boolean }): void;
  getCastState(): string;
  getCurrentSession(): CastSession | null;
  requestSession(): Promise<unknown>;
  endCurrentSession(stopCasting: boolean): void;
  addEventListener(type: string, handler: (e: CastStateEvent & SessionStateEvent) => void): void;
  removeEventListener(type: string, handler: (e: CastStateEvent & SessionStateEvent) => void): void;
}

export interface RemotePlayer {
  isConnected: boolean;
  isMediaLoaded: boolean;
  currentTime: number;
  duration: number;
  isPaused: boolean;
  playerState: string | null;
  volumeLevel: number;
  isMuted: boolean;
}

export interface RemotePlayerChange {
  field: string;
  value: unknown;
}

export interface RemotePlayerController {
  addEventListener(type: string, handler: (e: RemotePlayerChange) => void): void;
  removeEventListener(type: string, handler: (e: RemotePlayerChange) => void): void;
  playOrPause(): void;
  stop(): void;
  seek(): void;
  setVolumeLevel(): void;
  muteOrUnmute(): void;
}

export interface CastFramework {
  CastContext: { getInstance(): CastContext };
  CastContextEventType: { CAST_STATE_CHANGED: string; SESSION_STATE_CHANGED: string };
  CastState: { NO_DEVICES_AVAILABLE: string; NOT_CONNECTED: string; CONNECTING: string; CONNECTED: string };
  SessionState: { SESSION_STARTED: string; SESSION_RESUMED: string; SESSION_ENDED: string; SESSION_START_FAILED: string };
  RemotePlayer: new () => RemotePlayer;
  RemotePlayerController: new (player: RemotePlayer) => RemotePlayerController;
  RemotePlayerEventType: { ANY_CHANGE: string };
}

export interface ChromeCast {
  AutoJoinPolicy: { ORIGIN_SCOPED: string };
  Image: new (url: string) => CastImage;
  media: {
    DEFAULT_MEDIA_RECEIVER_APP_ID?: string;
    MediaInfo: new (contentId: string, contentType: string) => MediaInfo;
    GenericMediaMetadata: new () => GenericMediaMetadata;
    LoadRequest: new (mediaInfo: MediaInfo) => LoadRequest;
    Track: new (trackId: number, trackType: string) => CastTrack;
    TextTrackStyle: new () => TextTrackStyle;
    EditTracksInfoRequest: new (activeTrackIds: number[]) => EditTracksInfoRequest;
    TrackType: { TEXT: string };
    TextTrackType: { SUBTITLES: string };
    StreamType: { BUFFERED: string };
    HlsSegmentFormat?: { FMP4: string };
    HlsVideoSegmentFormat?: { FMP4: string };
    PlayerState: { IDLE: string; PLAYING: string; PAUSED: string; BUFFERING: string };
    IdleReason: { FINISHED: string; ERROR: string };
  };
}

export interface CastApi {
  framework: CastFramework;
  chrome: ChromeCast;
}

interface CastWindow {
  __onGCastApiAvailable?: (available: boolean) => void;
  cast?: { framework?: CastFramework };
  chrome?: { cast?: ChromeCast };
}

const castWindow = () => window as unknown as CastWindow;

/** Whether this browser could cast at all: a Chrome-based browser that is not on iOS (where Chrome is WebKit). */
export function canTryCast(ua: string, hasChrome: boolean): boolean {
  if (/iPhone|iPad|iPod/.test(ua)) return false;
  if (/Firefox|FxiOS/.test(ua)) return false;
  return hasChrome || /Chrome|CriOS|Edg\//.test(ua);
}

let loading: Promise<CastApi | null> | null = null;

function current(): CastApi | null {
  const w = castWindow();
  const framework = w.cast?.framework;
  const chromeCast = w.chrome?.cast;
  return framework && chromeCast?.media ? { framework, chrome: chromeCast } : null;
}

/** Loads the Cast sender SDK once; null when the browser can't cast or the script did not load (blocked, offline). */
export function loadCastSdk(): Promise<CastApi | null> {
  if (loading) return loading;
  if (typeof window === 'undefined' || !canTryCast(navigator.userAgent, 'chrome' in window)) return Promise.resolve(null);
  loading = new Promise<CastApi | null>((resolve) => {
    const ready = current();
    if (ready) {
      resolve(ready);
      return;
    }
    const timeout = window.setTimeout(() => resolve(null), 15000);
    castWindow().__onGCastApiAvailable = (available) => {
      window.clearTimeout(timeout);
      resolve(available ? current() : null);
    };
    const script = document.createElement('script');
    script.src = CAST_SDK_URL;
    script.async = true;
    script.onerror = () => {
      window.clearTimeout(timeout);
      resolve(null);
    };
    document.head.appendChild(script);
  });
  return loading;
}
