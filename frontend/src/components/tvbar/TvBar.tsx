/**
 * @file TvBar.tsx
 * @description The bar for a TV that plays Reel (Play on TV, the server drives it), on every page of the app. It renders null unless a paired TV plays, loads or holds something
 * from Reel, so it comes back after a reload, on another device, and after the TV moved on to the next episode.
 * Desktop (TvBand): a strip floating at the bottom of the stage: the picture with the TV glyph, title and episode with
 * the TV's name, back 10 s / play-pause / forward 10 s, the scrubber with time gone and time left, Open the player and
 * Stop. Phone (TvCapsule): a capsule above the tab bar: picture, title, the TV and time left, play/pause, a line for
 * how far in; tap or swipe up opens the player, × (while paused) or a swipe down while paused stops the TV.
 * Opening goes to the player for what the TV plays now, which joins the TV, so its controls drive it again.
 * Contract: `<div data-tvbar data-state>`; the shell pads its scroll areas while `html[data-tvbar-shown]` is set.
 * Used by: AppShell.
 */
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { imageUrl } from '@/api/client';
import type { TvNow } from '@/api/types';
import { playHref } from '@/components/title/playing';
import { clock, minutes } from '@/lib/format';
import { seek, shownPosition, skip, stopTv, togglePlay, useTvBar } from './store';
import '@/components/player/icons';
import './tvbar.css';

const SWIPE = 36;

/** Re-renders once a second while the TV plays, so the time runs on. */
function useTick(on: boolean): void {
  const [, set] = useState(0);
  useEffect(() => {
    if (!on) return;
    const id = window.setInterval(() => set((n) => n + 1), 1000);
    return () => window.clearInterval(id);
  }, [on]);
}

/** Marks the page while the bar shows, so scroll areas end clear of it. */
function useMarkPage(on: boolean): void {
  useEffect(() => {
    if (!on) return;
    document.documentElement.dataset.tvbarShown = 'true';
    return () => {
      delete document.documentElement.dataset.tvbarShown;
    };
  }, [on]);
}

function useTvShown() {
  const device = useTvBar((s) => s.device);
  const now = useTvBar((s) => s.now);
  const at = useTvBar((s) => s.at);
  const skipTo = useTvBar((s) => s.skipTo);
  useTick(now?.state === 'playing');
  useMarkPage(Boolean(device && now));
  const navigate = useNavigate();
  if (!device || !now) return null;
  const position = shownPosition({ now, at, skipTo });
  const open = () => void navigate({ href: playHref(now.file_id, now.episode_id || undefined) });
  return { device, now, position, open };
}

function artOf(now: TvNow): string {
  const item = now.item;
  return item.still ? imageUrl(item.still, 'w300') : item.backdrop ? imageUrl(item.backdrop, 'w300') : imageUrl(item.poster, 'w185');
}

function leftText(now: TvNow, position: number): string {
  return now.duration > 0 ? `${minutes(now.duration - position)} left` : '';
}

function PlayButton({ now, size, icon }: { now: TvNow; size: number; icon: number }) {
  const loading = now.state === 'loading';
  const paused = now.state === 'paused';
  return (
    <button
      type="button"
      className="tvb-btn tvb-play"
      style={{ width: size, height: size }}
      onClick={togglePlay}
      disabled={loading}
      aria-label={loading ? 'Starting on the TV' : paused ? 'Play' : 'Pause'}
      title={loading ? 'Starting on the TV' : paused ? 'Play' : 'Pause'}
      data-testid="tvbar-play"
    >
      {loading ? <span className="tvb-spin" aria-hidden="true" /> : <LineIcon name={paused ? 'play' : 'pause'} size={icon} inherit />}
    </button>
  );
}

/** The scrubber: drag or click to pick a place, the seek goes on release; arrows move 10 s. */
function Scrubber({ position, duration }: { position: number; duration: number }) {
  const track = useRef<HTMLSpanElement>(null);
  const [drag, setDrag] = useState<number | null>(null);
  const shown = drag ?? position;
  const fraction = duration > 0 ? Math.min(1, Math.max(0, shown / duration)) : 0;
  const at = (clientX: number): number => {
    const rect = track.current?.getBoundingClientRect();
    if (!rect || rect.width === 0 || !(duration > 0)) return position;
    return Math.max(0, Math.min(1, (clientX - rect.left) / rect.width)) * duration;
  };
  return (
    <span
      className="tvb-scrub"
      role="slider"
      tabIndex={0}
      aria-label="Position"
      aria-valuemin={0}
      aria-valuemax={Math.round(duration)}
      aria-valuenow={Math.round(shown)}
      aria-valuetext={`${clock(shown)} of ${clock(duration)}`}
      data-testid="tvbar-scrubber"
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture?.(e.pointerId);
        setDrag(at(e.clientX));
      }}
      onPointerMove={(e) => {
        if (drag !== null) setDrag(at(e.clientX));
      }}
      onPointerUp={(e) => {
        if (drag !== null) seek(at(e.clientX));
        setDrag(null);
      }}
      onPointerCancel={() => setDrag(null)}
      onKeyDown={(e) => {
        if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
          e.preventDefault();
          skip(e.key === 'ArrowRight' ? 10 : -10);
        }
      }}
    >
      <span className="tvb-scrub-track" ref={track}>
        <span className="tvb-scrub-fill" style={{ width: `${fraction * 100}%` }} />
        <span className="tvb-scrub-thumb" style={{ left: `${fraction * 100}%` }} />
      </span>
    </span>
  );
}

function Art({ now, onOpen, label }: { now: TvNow; onOpen: () => void; label: string }) {
  const src = artOf(now);
  return (
    <button type="button" className="tvb-art" onClick={onOpen} aria-label={label} tabIndex={-1}>
      {src && <img src={src} alt="" decoding="async" draggable={false} />}
      <span className="tvb-where" aria-hidden="true">
        <LineIcon name="tvplay" size={13} inherit />
      </span>
    </button>
  );
}

export function TvBand() {
  const shown = useTvShown();
  if (!shown) return null;
  const { device, now, position, open } = shown;
  const item = now.item;
  const episode = item.kind === 'series' ? item.subtitle : '';
  const openLabel = `Open ${item.title} in the player`;
  return (
    <div className="tvb-dock">
      <div className="tvb" data-tvbar data-state={now.state} role="group" aria-label={`Playing on ${device.name}: ${item.title}`} data-testid="tvbar">
        <Art now={now} onOpen={open} label={openLabel} />
        <button type="button" className="tvb-open" onClick={open} aria-label={openLabel} title="Open the player">
          <span className="tvb-title">{item.title}</span>
          <span className="tvb-meta">{[episode, `On ${device.name}`].filter(Boolean).join(' · ')}</span>
        </button>
        <span className="tvb-controls">
          <button type="button" className="tvb-btn" onClick={() => skip(-10)} aria-label="Back 10 seconds" title="Back 10 seconds" data-testid="tvbar-back">
            <LineIcon name="replay10" size={20} inherit />
          </button>
          <PlayButton now={now} size={38} icon={17} />
          <button type="button" className="tvb-btn" onClick={() => skip(10)} aria-label="Forward 10 seconds" title="Forward 10 seconds" data-testid="tvbar-forward">
            <LineIcon name="forward10" size={20} inherit />
          </button>
        </span>
        <span className="tvb-scrubrow">
          <span className="tvb-time tvb-time-now" data-testid="tvbar-elapsed">
            {clock(position)}
          </span>
          <Scrubber position={position} duration={now.duration} />
          <span className="tvb-time" data-testid="tvbar-left">
            {now.duration > 0 ? `−${clock(now.duration - position)}` : ''}
          </span>
        </span>
        <button type="button" className="tvb-btn tvb-end" onClick={open} aria-label="Open the player" title="Open the player" data-testid="tvbar-open">
          <LineIcon name="chevronup" size={17} inherit />
        </button>
        <span className="tvb-sep" aria-hidden="true" />
        <button type="button" className="tvb-btn tvb-end" onClick={stopTv} aria-label={`Stop playing on ${device.name}`} title={`Stop playing on ${device.name}`} data-testid="tvbar-stop">
          <LineIcon name="close" size={16} inherit />
        </button>
      </div>
    </div>
  );
}

export function TvCapsule() {
  const shown = useTvShown();
  const start = useRef<{ x: number; y: number } | null>(null);
  const swiped = useRef(false);
  if (!shown) return null;
  const { device, now, position, open } = shown;
  const item = now.item;
  const paused = now.state === 'paused';
  const fraction = now.duration > 0 ? Math.min(1, position / now.duration) : 0;
  const meta = [`On ${device.name}`, leftText(now, position)].filter(Boolean).join(' · ');
  const title = item.kind === 'series' && item.subtitle ? `${item.title} · ${item.subtitle.split(' · ')[0]}` : item.title;
  return (
    <div
      className="tvb tvb-cap"
      data-tvbar
      data-state={now.state}
      data-testid="tvbar"
      role="group"
      aria-label={`Playing on ${device.name}: ${item.title}`}
      onPointerDown={(e) => {
        if ((e.target as HTMLElement).closest('.tvb-btn')) return;
        start.current = { x: e.clientX, y: e.clientY };
        swiped.current = false;
      }}
      onPointerUp={(e) => {
        const from = start.current;
        start.current = null;
        if (!from) return;
        const dy = e.clientY - from.y;
        if (Math.abs(dy) < SWIPE || Math.abs(dy) < Math.abs(e.clientX - from.x)) return;
        swiped.current = true;
        if (dy < 0) open();
        else if (paused) stopTv();
      }}
      onPointerCancel={() => {
        start.current = null;
      }}
    >
      <Art now={now} onOpen={open} label={`Open ${item.title} in the player`} />
      <button
        type="button"
        className="tvb-open"
        aria-label={`Open ${item.title} in the player`}
        data-testid="tvbar-open"
        onClick={() => {
          if (swiped.current) {
            swiped.current = false;
            return;
          }
          open();
        }}
      >
        <span className="tvb-title">{title}</span>
        <span className="tvb-meta">{meta}</span>
      </button>
      <PlayButton now={now} size={36} icon={15} />
      {paused && (
        <button type="button" className="tvb-btn tvb-end" onClick={stopTv} aria-label={`Stop playing on ${device.name}`} title="Stop" data-testid="tvbar-stop">
          <LineIcon name="close" size={15} inherit />
        </button>
      )}
      <span className="tvb-line" aria-hidden="true">
        <i style={{ width: `${fraction * 100}%` }} />
      </span>
    </div>
  );
}
