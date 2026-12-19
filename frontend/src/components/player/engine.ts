/**
 * @file engine.ts
 * @description Puts a plan's stream into the <video>: a file URL as is, an HLS playlist natively, or the playlist
 * through hls.js (loaded on demand, light build). Rules: hls.js starts at the asked stream time, not at the live edge
 * (a remux playlist is an EVENT playlist that grows while ffmpeg runs, and hls.js would treat it as live); a network
 * or media error hls.js can't recover from is passed on once, never retried here (the controller re-plans);
 * `detach` leaves the element empty so a stale stream never keeps loading.
 * Used by: controller.ts.
 */
import type Hls from 'hls.js';
import type { ErrorData } from 'hls.js';
import type { Engine } from './model';

export interface Attachment {
  engine: Engine;
  /** Stops loading (casting took over) without dropping the picture. */
  stopLoad: () => void;
  detach: () => void;
}

const idle = (engine: Engine): Attachment => ({ engine, stopLoad: () => undefined, detach: () => undefined });

/**
 * Loads the stream at url into video. onFatal is called when hls.js gives up. wanted() is asked again after hls.js
 * has loaded: when another plan took over meanwhile, the element is left alone.
 */
export async function attachStream(
  video: HTMLVideoElement,
  url: string,
  engine: Engine,
  startStream: number,
  onFatal: (message: string, network: boolean) => void,
  wanted: () => boolean,
): Promise<Attachment> {
  if (engine === 'file' || engine === 'native') {
    video.src = url;
    video.load();
    return {
      engine,
      stopLoad: () => undefined,
      detach: () => emptyVideo(video),
    };
  }
  if (engine !== 'hlsjs') {
    emptyVideo(video);
    return idle(engine);
  }
  const { default: HlsClass } = await import('hls.js/light');
  if (!wanted()) return idle(engine);
  const hls: Hls = new HlsClass({
    startPosition: Math.max(0, startStream),
    maxBufferLength: 30,
    maxMaxBufferLength: 120,
    backBufferLength: 90,
    enableWorker: true,
    lowLatencyMode: false,
  });
  let recoveries = 0;
  hls.on(HlsClass.Events.ERROR, (_event, data: ErrorData) => {
    if (!data.fatal) return;
    if (data.type === HlsClass.ErrorTypes.MEDIA_ERROR && recoveries < 2) {
      recoveries++;
      hls.recoverMediaError();
      return;
    }
    const network = data.type === HlsClass.ErrorTypes.NETWORK_ERROR;
    onFatal(network ? 'The stream stopped answering.' : 'The browser could not play this stream.', network);
  });
  hls.loadSource(url);
  hls.attachMedia(video);
  return {
    engine,
    stopLoad: () => hls.stopLoad(),
    detach: () => {
      hls.destroy();
      emptyVideo(video);
    },
  };
}

export function emptyVideo(video: HTMLVideoElement): void {
  try {
    video.pause();
  } catch {
    /* not loaded */
  }
  if (video.hasAttribute('src') || video.currentSrc) {
    video.removeAttribute('src');
    video.load();
  }
}
