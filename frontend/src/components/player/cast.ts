/**
 * @file cast.ts
 * @description Chromecast through the Cast Web Sender (CAF) and Google's Default Media Receiver: whether a device is
 * around, connecting, loading a Reel stream (absolute signed URL, metadata and artwork, WebVTT text tracks, fMP4 HLS
 * flags) and driving the remote player (play/pause, seek, volume, subtitles, stop). Rules: the SDK is loaded on demand
 * (cast-sdk.ts) and options are set once per page; a CastLink never ends the Cast session when the player closes
 * (the TV keeps playing), it only removes its listeners. Times here are stream times; the controller adds start_at.
 * Used by: controller.ts.
 */
import {
  DEFAULT_RECEIVER,
  loadCastSdk,
  type CastApi,
  type CastContext,
  type CastStateEvent,
  type RemotePlayer,
  type RemotePlayerController,
  type SessionStateEvent,
} from './cast-sdk';

export type CastAvailability = 'unavailable' | 'available' | 'connecting' | 'connected';

export interface RemoteState {
  loaded: boolean;
  time: number;
  duration: number;
  paused: boolean;
  /** The receiver's player state: IDLE, PLAYING, PAUSED, BUFFERING. */
  state: string;
  finished: boolean;
  /** The receiver gave up on the media (it could not decode or fetch it). */
  failed: boolean;
  volume: number;
  muted: boolean;
}

export interface CastHandlers {
  availability: (state: CastAvailability, device: string) => void;
  /** A session started (from Reel's button or Chrome's own menu) or was resumed after a reload. */
  sessionStarted: () => void;
  sessionEnded: () => void;
  remote: (state: RemoteState) => void;
}

export interface CastSubtitle {
  id: number;
  url: string;
  label: string;
  language: string;
}

export interface CastMedia {
  url: string;
  mime: string;
  hls: boolean;
  title: string;
  subtitle: string;
  image: string;
  /** Stream time to start at. */
  start: number;
  duration: number;
  subtitles: CastSubtitle[];
  activeSubtitle: number | null;
}

let configured = false;

export class CastLink {
  private api: CastApi | null = null;
  private context: CastContext | null = null;
  private player: RemotePlayer | null = null;
  private controller: RemotePlayerController | null = null;
  private disposed = false;
  private readonly handlers: CastHandlers;

  constructor(handlers: CastHandlers) {
    this.handlers = handlers;
  }

  async init(): Promise<void> {
    const api = await loadCastSdk();
    if (!api || this.disposed) return;
    this.api = api;
    const { framework, chrome } = api;
    const context = framework.CastContext.getInstance();
    if (!configured) {
      context.setOptions({
        receiverApplicationId: chrome.media.DEFAULT_MEDIA_RECEIVER_APP_ID ?? DEFAULT_RECEIVER,
        autoJoinPolicy: chrome.AutoJoinPolicy.ORIGIN_SCOPED,
        resumeSavedSession: true,
      });
      configured = true;
    }
    this.context = context;
    this.player = new framework.RemotePlayer();
    this.controller = new framework.RemotePlayerController(this.player);
    context.addEventListener(framework.CastContextEventType.CAST_STATE_CHANGED, this.onCastState);
    context.addEventListener(framework.CastContextEventType.SESSION_STATE_CHANGED, this.onSessionState);
    this.controller.addEventListener(framework.RemotePlayerEventType.ANY_CHANGE, this.onRemoteChange);
    this.report(context.getCastState());
  }

  dispose(): void {
    this.disposed = true;
    const fw = this.api?.framework;
    if (fw && this.context) {
      this.context.removeEventListener(fw.CastContextEventType.CAST_STATE_CHANGED, this.onCastState);
      this.context.removeEventListener(fw.CastContextEventType.SESSION_STATE_CHANGED, this.onSessionState);
    }
    if (fw && this.controller) this.controller.removeEventListener(fw.RemotePlayerEventType.ANY_CHANGE, this.onRemoteChange);
    this.controller = null;
    this.player = null;
    this.context = null;
  }

  /** A Cast session is open (a device is connected to this page). */
  connected(): boolean {
    return Boolean(this.context?.getCurrentSession());
  }

  device(): string {
    try {
      return this.context?.getCurrentSession()?.getCastDevice().friendlyName ?? '';
    } catch {
      return '';
    }
  }

  /** Opens Chrome's device picker; true when a session is open afterwards (false when the person closed the picker). */
  async connect(): Promise<boolean> {
    if (!this.context) return false;
    if (this.connected()) return true;
    try {
      await this.context.requestSession();
    } catch {
      return false;
    }
    return this.connected();
  }

  async load(media: CastMedia): Promise<void> {
    const session = this.context?.getCurrentSession();
    const api = this.api;
    if (!session || !api) throw new Error('No Chromecast is connected.');
    const m = api.chrome.media;
    const info = new m.MediaInfo(media.url, media.mime);
    info.streamType = m.StreamType.BUFFERED;
    if (media.duration > 0) info.duration = media.duration;
    if (media.hls) {
      info.hlsSegmentFormat = m.HlsSegmentFormat?.FMP4 ?? 'fmp4';
      info.hlsVideoSegmentFormat = m.HlsVideoSegmentFormat?.FMP4 ?? 'fmp4';
    }
    const meta = new m.GenericMediaMetadata();
    meta.title = media.title;
    meta.subtitle = media.subtitle;
    meta.images = media.image ? [new api.chrome.Image(media.image)] : [];
    info.metadata = meta;
    info.tracks = media.subtitles.map((s) => {
      const t = new m.Track(s.id, m.TrackType.TEXT);
      t.trackContentId = s.url;
      t.trackContentType = 'text/vtt';
      t.subtype = m.TextTrackType.SUBTITLES;
      t.name = s.label;
      t.language = s.language || 'und';
      return t;
    });
    const style = new m.TextTrackStyle();
    style.backgroundColor = '#00000099';
    style.foregroundColor = '#FFFFFFFF';
    info.textTrackStyle = style;
    const request = new m.LoadRequest(info);
    request.currentTime = Math.max(0, media.start);
    request.autoplay = true;
    request.activeTrackIds = media.activeSubtitle !== null ? [media.activeSubtitle] : [];
    const result = await session.loadMedia(request);
    // The SDK resolves with an error code on some failures instead of rejecting.
    if (typeof result === 'string' && result) throw new Error(`The Chromecast could not load the stream (${result}).`);
  }

  playOrPause(): void {
    this.controller?.playOrPause();
  }

  seek(streamTime: number): void {
    if (!this.player || !this.controller) return;
    this.player.currentTime = Math.max(0, streamTime);
    this.controller.seek();
  }

  setVolume(level: number): void {
    if (!this.player || !this.controller) return;
    this.player.volumeLevel = Math.min(1, Math.max(0, level));
    this.controller.setVolumeLevel();
  }

  toggleMute(): void {
    this.controller?.muteOrUnmute();
  }

  setSubtitle(id: number | null): void {
    const media = this.context?.getCurrentSession()?.getMediaSession();
    if (!media || !this.api) return;
    const request = new this.api.chrome.media.EditTracksInfoRequest(id === null ? [] : [id]);
    media.editTracksInfo(request, () => undefined, () => undefined);
  }

  /** Stops the receiver and leaves the Cast session (the TV goes back to its idle screen). */
  stop(): void {
    this.context?.endCurrentSession(true);
  }

  remote(): RemoteState | null {
    const p = this.player;
    if (!p) return null;
    const idle = this.api?.chrome.media.PlayerState.IDLE ?? 'IDLE';
    const finishedReason = this.api?.chrome.media.IdleReason.FINISHED ?? 'FINISHED';
    const errorReason = this.api?.chrome.media.IdleReason.ERROR ?? 'ERROR';
    let idleReason: string | null | undefined;
    try {
      idleReason = this.context?.getCurrentSession()?.getMediaSession()?.idleReason;
    } catch {
      idleReason = null;
    }
    return {
      loaded: p.isMediaLoaded,
      time: p.currentTime,
      duration: p.duration,
      paused: p.isPaused,
      state: p.playerState ?? idle,
      finished: p.playerState === idle && idleReason === finishedReason,
      failed: p.playerState === idle && idleReason === errorReason,
      volume: p.volumeLevel,
      muted: p.isMuted,
    };
  }

  private report(castState: string): void {
    const s = this.api?.framework.CastState;
    if (!s) return;
    const state: CastAvailability =
      castState === s.CONNECTED ? 'connected' : castState === s.CONNECTING ? 'connecting' : castState === s.NOT_CONNECTED ? 'available' : 'unavailable';
    this.handlers.availability(state, this.device());
  }

  private onCastState = (e: CastStateEvent) => {
    if (!this.disposed) this.report(e.castState);
  };

  private onSessionState = (e: SessionStateEvent) => {
    const s = this.api?.framework.SessionState;
    if (this.disposed || !s) return;
    if (e.sessionState === s.SESSION_STARTED || e.sessionState === s.SESSION_RESUMED) this.handlers.sessionStarted();
    else if (e.sessionState === s.SESSION_ENDED) this.handlers.sessionEnded();
  };

  private onRemoteChange = () => {
    if (this.disposed) return;
    const state = this.remote();
    if (state) this.handlers.remote(state);
  };
}
