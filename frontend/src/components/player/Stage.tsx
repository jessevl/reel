/**
 * @file Stage.tsx
 * @description The player's screen: the <video>, the overlays and bars, and how a person drives it. Keyboard:
 * space/k play-pause, j/l ±10 s, ←/→ ±5 s, ↑/↓ volume, f fullscreen, m mute, c subtitles, i info, Escape closes a
 * menu or goes back to the title. Mouse: click plays/pauses, double-click is fullscreen. Touch: a tap shows or hides
 * the controls, a double tap on the left or right third seeks 10 s. Rules: the controls hide after 3 s without
 * input while playing, never while paused, a menu is open, the resume question shows or the TV is playing; keys
 * typed into a field or pressed on a focused button keep their own meaning, and so do keys pressed in the report
 * sheet (only Escape closes it); a tap on the picture closes a menu but not the report sheet.
 * Used by: PlayerScreen.tsx.
 */
import { useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useRef, useState, type PointerEvent, type RefObject } from 'react';
import { imageUrl } from '@/api/client';
import type { PlayItem } from '@/api/types';
import { useAuth } from '@/stores/auth';
import { usePlayback } from './context';
import { BottomBar, TopBar } from './Controls';
import { Unplayable } from './Elsewhere';
import { InfoPanel } from './Menus';
import { ReportButton, ReportSheet } from './ReportSheet';
import { TimingPanel } from './Timing';
import { autoplayNext } from './model';
import { AirPlayCard, Busy, CastCard, FaultCard, ResumePrompt, SeekFlash, UpNext } from './Overlays';
import { usePlayer } from './store';
import { exitFullscreen } from './webkit';

type Side = 'left' | 'mid' | 'right';
const IDLE_MS = 3000;

export function Stage({ videoRef, device }: { videoRef: RefObject<HTMLVideoElement | null>; device: string }) {
  const ctl = usePlayback();
  const navigate = useNavigate();
  const rootRef = useRef<HTMLDivElement>(null);
  const status = usePlayer((s) => s.status);
  const error = usePlayer((s) => s.error);
  const plan = usePlayer((s) => s.plan);
  const engine = usePlayer((s) => s.engine);
  const controls = usePlayer((s) => s.controls);
  const paused = usePlayer((s) => s.paused);
  const panel = usePlayer((s) => s.panel);
  const resumeAt = usePlayer((s) => s.resumeAt);
  const castPhase = usePlayer((s) => s.cast.phase);
  const subtitleSize = usePlayer((s) => s.subtitleSize);
  const started = usePlayer((s) => s.started);
  const autoplayPref = useAuth((s) => s.me?.preferences['player.autoplay_next']);
  const titleId = plan?.item.title_id;
  const casting = castPhase === 'casting';

  const goBack = useCallback(() => {
    if (titleId) void navigate({ to: '/title/$id', params: { id: titleId } });
    else if (window.history.length > 1) window.history.back();
    else void navigate({ to: '/' });
  }, [navigate, titleId]);

  const goNext = useCallback(
    (next: PlayItem) => void navigate({ to: '/play/$fileId', params: { fileId: next.file_id }, search: next.episode_id ? { episode: next.episode_id } : {} }),
    [navigate],
  );

  const fullscreen = useCallback(() => {
    if (rootRef.current) void ctl.toggleFullscreen(rootRef.current);
  }, [ctl]);

  // Controls hide after 3 s idle while playing.
  const idle = useRef(0);
  const bump = useCallback(() => {
    const s = usePlayer.getState();
    if (!s.controls) s.setControls(true);
    window.clearTimeout(idle.current);
    idle.current = window.setTimeout(() => {
      const st = usePlayer.getState();
      if (!st.paused && !st.panel && st.cast.phase !== 'casting' && st.resumeAt === null && !st.fault && !st.airplay.active) st.setControls(false);
    }, IDLE_MS);
  }, []);
  useEffect(() => {
    bump();
    const unsubscribe = usePlayer.subscribe((s, prev) => {
      if (s.paused !== prev.paused || s.panel !== prev.panel) bump();
    });
    return () => {
      unsubscribe();
      window.clearTimeout(idle.current);
    };
  }, [bump]);

  // Keyboard shortcuts.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target instanceof HTMLElement ? e.target : null;
      if (target?.closest('input, textarea, select, [contenteditable="true"]')) return;
      if (target?.closest('[data-player-sheet]') && e.key !== 'Escape') return;
      const onControl = Boolean(target?.closest('button, a, [role="slider"]'));
      const s = usePlayer.getState();
      const playable = s.engine !== 'none' || s.cast.phase === 'casting';
      let handled = true;
      switch (e.key) {
        case ' ':
          if (onControl || !playable) return;
          ctl.togglePlay();
          break;
        case 'k':
        case 'K':
          if (playable) ctl.togglePlay();
          break;
        case 'j':
        case 'J':
          ctl.skip(-10);
          break;
        case 'l':
        case 'L':
          ctl.skip(10);
          break;
        case 'ArrowLeft':
          if (target?.closest('[role="slider"]')) return;
          ctl.skip(-5);
          break;
        case 'ArrowRight':
          if (target?.closest('[role="slider"]')) return;
          ctl.skip(5);
          break;
        case 'ArrowUp':
          if (target?.closest('[role="menu"], [role="slider"]')) return;
          ctl.setVolume((s.muted ? 0 : s.volume) + 0.1);
          break;
        case 'ArrowDown':
          if (target?.closest('[role="menu"], [role="slider"]')) return;
          ctl.setVolume((s.muted ? 0 : s.volume) - 0.1);
          break;
        case 'f':
        case 'F':
          if (s.cast.phase !== 'casting') fullscreen();
          break;
        case 'm':
        case 'M':
          ctl.toggleMute();
          break;
        case 'c':
        case 'C':
          ctl.toggleSubtitles();
          break;
        case 'i':
        case 'I':
          s.togglePanel('info');
          break;
        case 'Escape':
          if (s.panel) s.setPanel(null);
          else if (s.fullscreen) void exitFullscreen();
          else goBack();
          break;
        default:
          handled = false;
      }
      if (handled) {
        e.preventDefault();
        bump();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [ctl, bump, goBack, fullscreen]);

  // Pointer: click/tap on the picture.
  const lastTap = useRef<{ t: number; side: Side } | null>(null);
  const lastPointer = useRef('mouse');
  const single = useRef(0);
  const flashTimer = useRef(0);
  const flashCount = useRef(0);
  const [flash, setFlash] = useState<{ side: 'left' | 'right'; n: number } | null>(null);
  useEffect(
    () => () => {
      window.clearTimeout(single.current);
      window.clearTimeout(flashTimer.current);
    },
    [],
  );

  const onTap = (e: PointerEvent<HTMLDivElement>) => {
    lastPointer.current = e.pointerType;
    const s = usePlayer.getState();
    if (s.panel) {
      if (s.panel !== 'report') s.setPanel(null);
      return;
    }
    if (e.pointerType === 'mouse') {
      if (e.button !== 0) return;
      ctl.togglePlay();
      bump();
      return;
    }
    const rect = e.currentTarget.getBoundingClientRect();
    const x = rect.width ? (e.clientX - rect.left) / rect.width : 0.5;
    const side: Side = x < 0.35 ? 'left' : x > 0.65 ? 'right' : 'mid';
    const last = lastTap.current;
    lastTap.current = { t: e.timeStamp, side };
    if (last && e.timeStamp - last.t < 320 && side !== 'mid' && last.side === side) {
      window.clearTimeout(single.current);
      ctl.skip(side === 'left' ? -10 : 10);
      flashCount.current += 1;
      setFlash({ side, n: flashCount.current });
      window.clearTimeout(flashTimer.current);
      flashTimer.current = window.setTimeout(() => setFlash(null), 650);
      return;
    }
    window.clearTimeout(single.current);
    single.current = window.setTimeout(() => {
      const st = usePlayer.getState();
      if (st.controls && !st.paused) st.setControls(false);
      else bump();
    }, 280);
  };

  const visible = controls || paused || panel !== null || casting || resumeAt !== null;
  const unplayable = plan?.method === 'unplayable' && !casting && castPhase !== 'connecting';
  const playable = engine !== 'none' || casting;
  const backdrop = !started && !casting && plan && plan.method !== 'unplayable';

  return (
    <div
      ref={rootRef}
      className={`lp-root ${visible ? 'lp-show' : 'lp-hide'}`}
      data-cue={subtitleSize}
      onPointerMove={(e) => e.pointerType === 'mouse' && bump()}
      onPointerDown={(e) => {
        if (!(e.target instanceof Element && e.target.closest('.lp-gesture'))) bump();
      }}
    >
      {/* x-webkit-airplay: Safari offers AirPlay for this element (the controller also sets it). */}
      <video ref={videoRef} className={`lp-video${playable && !casting ? '' : ' is-idle'}`} playsInline preload="auto" x-webkit-airplay="allow" />
      {backdrop && plan.item.backdrop && <div className="lp-poster" aria-hidden="true" style={{ backgroundImage: `url("${imageUrl(plan.item.backdrop, 'w1280')}")` }} />}

      {status === 'error' && (
        <div className="lp-center-card lp-fault" role="alert">
          <p>{error ?? 'The player could not start.'}</p>
          <div className="lp-actions">
            <button type="button" className="lp-btn lp-btn-primary" onClick={() => ctl.retry()}>
              Try again
            </button>
            <button type="button" className="lp-btn" onClick={goBack}>
              Back
            </button>
            <ReportButton />
          </div>
        </div>
      )}
      {unplayable && plan && <Unplayable plan={plan} />}
      <CastCard />
      <AirPlayCard />
      {playable && !casting && <div className="lp-gesture" onPointerUp={onTap} onDoubleClick={() => lastPointer.current === 'mouse' && fullscreen()} />}
      <Busy />
      {flash && <SeekFlash side={flash.side} n={flash.n} />}
      <ResumePrompt />
      <FaultCard onBack={goBack} />
      {playable && <UpNext autoplay={autoplayNext(autoplayPref)} onGo={goNext} />}
      {panel === 'info' && <InfoPanel device={device} />}
      {panel === 'report' && plan && <ReportSheet plan={plan} device={device} />}
      {panel === 'timing' && <TimingPanel />}
      <TopBar onBack={goBack} />
      {playable && <BottomBar onFullscreen={fullscreen} />}
    </div>
  );
}
