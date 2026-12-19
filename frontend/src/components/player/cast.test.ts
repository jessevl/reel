/**
 * @file cast.test.ts
 * @description CastLink against a hand-made stand-in for the Cast Web Sender SDK: what a load request carries (content
 * type, HLS segment formats, start time, WebVTT tracks, active track, artwork) and how the remote state reports a
 * finished or failed receiver. The real SDK was not available; these tests pin what Reel asks of it.
 * Used by: vitest.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CastMedia } from './cast';

class Plain {
  [key: string]: unknown;
}

function fakeSdk(session: { loadMedia: (r: Record<string, unknown>) => Promise<unknown>; idleReason?: string }, player: Record<string, unknown>) {
  const context = {
    setOptions: vi.fn(),
    getCastState: () => 'NOT_CONNECTED',
    getCurrentSession: () => ({
      getCastDevice: () => ({ friendlyName: 'Living room' }),
      loadMedia: session.loadMedia,
      getMediaSession: () => ({ idleReason: session.idleReason, editTracksInfo: vi.fn() }),
    }),
    requestSession: vi.fn(),
    endCurrentSession: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  };
  const ctl = { addEventListener: vi.fn(), removeEventListener: vi.fn() };
  class MediaInfo extends Plain {
    constructor(
      public contentId: string,
      public contentType: string,
    ) {
      super();
    }
  }
  class LoadRequest extends Plain {
    constructor(public media: unknown) {
      super();
    }
  }
  class Track extends Plain {
    constructor(
      public trackId: number,
      public type: string,
    ) {
      super();
    }
  }
  class Image extends Plain {
    constructor(public url: string) {
      super();
    }
  }
  const w = window as unknown as Record<string, unknown>;
  w.cast = {
    framework: {
      CastContext: { getInstance: () => context },
      CastContextEventType: { CAST_STATE_CHANGED: 'c', SESSION_STATE_CHANGED: 's' },
      CastState: { NO_DEVICES_AVAILABLE: 'NO_DEVICES_AVAILABLE', NOT_CONNECTED: 'NOT_CONNECTED', CONNECTING: 'CONNECTING', CONNECTED: 'CONNECTED' },
      SessionState: { SESSION_STARTED: 'a', SESSION_RESUMED: 'b', SESSION_ENDED: 'c', SESSION_START_FAILED: 'd' },
      RemotePlayer: function () {
        return player;
      },
      RemotePlayerController: function () {
        return ctl;
      },
      RemotePlayerEventType: { ANY_CHANGE: 'any' },
    },
  };
  w.chrome = {
    cast: {
      AutoJoinPolicy: { ORIGIN_SCOPED: 'origin_scoped' },
      Image,
      media: {
        DEFAULT_MEDIA_RECEIVER_APP_ID: 'CC1AD845',
        MediaInfo,
        GenericMediaMetadata: Plain,
        LoadRequest,
        Track,
        TextTrackStyle: Plain,
        EditTracksInfoRequest: Plain,
        TrackType: { TEXT: 'TEXT' },
        TextTrackType: { SUBTITLES: 'SUBTITLES' },
        StreamType: { BUFFERED: 'BUFFERED' },
        HlsSegmentFormat: { FMP4: 'fmp4' },
        HlsVideoSegmentFormat: { FMP4: 'fmp4' },
        PlayerState: { IDLE: 'IDLE', PLAYING: 'PLAYING', PAUSED: 'PAUSED', BUFFERING: 'BUFFERING' },
        IdleReason: { FINISHED: 'FINISHED', ERROR: 'ERROR' },
      },
    },
  };
  return context;
}

const handlers = { availability: vi.fn(), sessionStarted: vi.fn(), sessionEnded: vi.fn(), remote: vi.fn() };

const media: CastMedia = {
  url: 'http://192.168.1.20:3014/stream/hls/tok/sess/index.m3u8',
  mime: 'application/vnd.apple.mpegurl',
  hls: true,
  title: 'Dune',
  subtitle: '2021',
  image: 'http://192.168.1.20:3014/images/x.jpg',
  start: 125,
  duration: 5370,
  subtitles: [{ id: 1, url: 'http://192.168.1.20:3014/stream/sub/t/f/s0.vtt', label: 'English', language: 'en' }],
  activeSubtitle: 1,
};

// cast-sdk.ts keeps the loaded SDK for the page; each test needs its own stand-in.
async function newLink() {
  vi.resetModules();
  const { CastLink } = await import('./cast');
  return new CastLink(handlers);
}

afterEach(() => {
  const w = window as unknown as Record<string, unknown>;
  delete w.cast;
  delete w.chrome;
});

describe('CastLink', () => {
  it('loads an HLS stream with the default receiver, fMP4 flags, WebVTT tracks and the start time', async () => {
    const loaded: Record<string, unknown>[] = [];
    const context = fakeSdk({ loadMedia: (r) => (loaded.push(r), Promise.resolve(undefined)) }, {});
    const link = await newLink();
    await link.init();
    expect(context.setOptions).toHaveBeenCalledWith(expect.objectContaining({ receiverApplicationId: 'CC1AD845', autoJoinPolicy: 'origin_scoped' }));
    await link.load(media);
    const request = loaded[0] as { media: Record<string, unknown>; currentTime: number; autoplay: boolean; activeTrackIds: number[] };
    expect(request.currentTime).toBe(125);
    expect(request.autoplay).toBe(true);
    expect(request.activeTrackIds).toEqual([1]);
    expect(request.media.contentId).toBe(media.url);
    expect(request.media.contentType).toBe('application/vnd.apple.mpegurl');
    expect(request.media.streamType).toBe('BUFFERED');
    expect(request.media.hlsSegmentFormat).toBe('fmp4');
    expect(request.media.hlsVideoSegmentFormat).toBe('fmp4');
    expect(request.media.duration).toBe(5370);
    const [track] = request.media.tracks as Record<string, unknown>[];
    expect(track).toMatchObject({ trackId: 1, trackContentId: media.subtitles[0].url, trackContentType: 'text/vtt', subtype: 'SUBTITLES', language: 'en' });
    link.dispose();
  });

  it('does not set HLS flags for a plain file and turns a returned error code into an error', async () => {
    const loaded: Record<string, unknown>[] = [];
    fakeSdk({ loadMedia: (r) => (loaded.push(r), Promise.resolve('LOAD_FAILED')) }, {});
    const link = await newLink();
    await link.init();
    await expect(link.load({ ...media, hls: false, mime: 'video/mp4', subtitles: [], activeSubtitle: null })).rejects.toThrow(/LOAD_FAILED/);
    expect((loaded[0].media as Record<string, unknown>).hlsSegmentFormat).toBeUndefined();
    expect(loaded[0].activeTrackIds).toEqual([]);
    link.dispose();
  });

  it('reports a receiver that ended with an error apart from one that finished', async () => {
    const player = { isMediaLoaded: false, currentTime: 0, duration: 0, isPaused: false, playerState: 'IDLE', volumeLevel: 1, isMuted: false };
    const session = { loadMedia: () => Promise.resolve(undefined), idleReason: 'ERROR' };
    fakeSdk(session, player);
    const link = await newLink();
    await link.init();
    expect(link.remote()).toMatchObject({ failed: true, finished: false });
    session.idleReason = 'FINISHED';
    expect(link.remote()).toMatchObject({ failed: false, finished: true });
    link.dispose();
  });
});
