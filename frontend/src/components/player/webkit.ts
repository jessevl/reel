/**
 * @file webkit.ts
 * @description Browser features the DOM typings leave out, typed by hand and wrapped so callers never test for them:
 * AirPlay (Safari's playback target picker), iPhone's native video fullscreen, Safari's presentation modes (picture in
 * picture), prefixed element fullscreen and screen orientation lock. Rules: every wrapper fails quietly (an orientation
 * lock or a fullscreen request the browser refuses is not an error the person needs to see).
 * Used by: controller.ts (AirPlay, fullscreen, picture in picture), Controls.tsx (which buttons show), Stage.tsx (Escape).
 */

export interface WebKitVideo extends HTMLVideoElement {
  webkitShowPlaybackTargetPicker?: () => void;
  webkitCurrentPlaybackTargetIsWireless?: boolean;
  webkitEnterFullscreen?: () => void;
  webkitExitFullscreen?: () => void;
  webkitSupportsFullscreen?: boolean;
  webkitDisplayingFullscreen?: boolean;
  webkitSupportsPresentationMode?: (mode: string) => boolean;
  webkitSetPresentationMode?: (mode: 'inline' | 'picture-in-picture' | 'fullscreen') => void;
  webkitPresentationMode?: string;
}

export interface PlaybackTargetAvailabilityEvent extends Event {
  availability: 'available' | 'not-available';
}

interface WebKitDocument extends Document {
  webkitFullscreenElement?: Element | null;
  webkitExitFullscreen?: () => Promise<void> | void;
}

interface WebKitElement extends HTMLElement {
  webkitRequestFullscreen?: () => Promise<void> | void;
}

interface LockableOrientation {
  lock?: (orientation: string) => Promise<void>;
  unlock?: () => void;
}

export const asWebKit = (video: HTMLVideoElement) => video as WebKitVideo;

/** Safari (macOS, iOS) offers AirPlay to a page that asks for it. */
export const hasAirPlay = () => typeof window !== 'undefined' && 'WebKitPlaybackTargetAvailabilityEvent' in window;

/** Apple's browsers, where native HLS is preferred so AirPlay and the lock screen get a plain URL. */
export function isAppleBrowser(ua: string, vendor: string): boolean {
  return /iPhone|iPad|iPod/.test(ua) || (vendor.includes('Apple') && /Safari/.test(ua) && !/Chrome|CriOS|Edg\//.test(ua));
}

export function fullscreenElement(): Element | null {
  const doc = document as WebKitDocument;
  return document.fullscreenElement ?? doc.webkitFullscreenElement ?? null;
}

/** Enters fullscreen on the player (or, on an iPhone, the video's own fullscreen) and turns a phone sideways. */
export async function enterFullscreen(root: HTMLElement, video: HTMLVideoElement | null): Promise<void> {
  const el = root as WebKitElement;
  try {
    if (el.requestFullscreen) await el.requestFullscreen({ navigationUI: 'hide' });
    else if (el.webkitRequestFullscreen) await el.webkitRequestFullscreen();
    else if (video && asWebKit(video).webkitEnterFullscreen) {
      asWebKit(video).webkitEnterFullscreen?.();
      return;
    } else return;
  } catch {
    if (video && asWebKit(video).webkitEnterFullscreen) asWebKit(video).webkitEnterFullscreen?.();
    return;
  }
  try {
    await (screen.orientation as unknown as LockableOrientation).lock?.('landscape');
  } catch {
    /* Desktop browsers and many phones refuse; the picture still fills the screen. */
  }
}

export async function exitFullscreen(): Promise<void> {
  const doc = document as WebKitDocument;
  try {
    (screen.orientation as unknown as LockableOrientation | undefined)?.unlock?.();
  } catch {
    /* nothing locked */
  }
  try {
    if (document.fullscreenElement && document.exitFullscreen) await document.exitFullscreen();
    else if (doc.webkitFullscreenElement && doc.webkitExitFullscreen) await doc.webkitExitFullscreen();
  } catch {
    /* already left */
  }
}

/** Picture in picture: the standard API, or Safari's presentation mode (answered once per page). */
let pipSupport: boolean | null = null;
export function canPictureInPicture(): boolean {
  if (pipSupport !== null) return pipSupport;
  if (typeof document === 'undefined') return false;
  const probe = asWebKit(document.createElement('video'));
  pipSupport = Boolean(document.pictureInPictureEnabled) || Boolean(probe.webkitSupportsPresentationMode?.('picture-in-picture'));
  return pipSupport;
}

export async function togglePictureInPicture(video: HTMLVideoElement): Promise<void> {
  const wk = asWebKit(video);
  try {
    if (document.pictureInPictureElement) await document.exitPictureInPicture();
    else if (document.pictureInPictureEnabled && video.requestPictureInPicture) await video.requestPictureInPicture();
    else if (wk.webkitSetPresentationMode) wk.webkitSetPresentationMode(wk.webkitPresentationMode === 'picture-in-picture' ? 'inline' : 'picture-in-picture');
  } catch {
    /* refused (no metadata yet, or not allowed) */
  }
}
