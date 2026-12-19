/**
 * @file Scrubber.tsx
 * @description The timeline: played part in coral, buffered ranges, chapter ticks, a knob, and a hover/drag label
 * with the time and chapter. Rules: the seek happens once, when the pointer lets go (a drag through a remux stream
 * must not start a new session per pixel); keyboard: ←/→ 5 s, PageUp/PageDown 1 min, Home/End; it is an ARIA slider
 * whose value text reads "31:42 of 52:10".
 * Used by: Controls.tsx.
 */
import { useRef, useState, type KeyboardEvent, type PointerEvent } from 'react';
import { clock } from '@/lib/format';
import { usePlayback } from './context';
import { chapterAt, chapterTicks, clamp } from './model';
import { usePlayer } from './store';

export function Scrubber() {
  const ctl = usePlayback();
  const time = usePlayer((s) => s.time);
  const duration = usePlayer((s) => s.duration);
  const buffered = usePlayer((s) => s.buffered);
  const casting = usePlayer((s) => s.cast.phase === 'casting');
  const chapters = usePlayer((s) => (s.cast.phase === 'casting' ? s.cast.plan?.chapters : s.plan?.chapters));
  const ref = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<number | null>(null);
  const [hover, setHover] = useState<{ x: number; t: number } | null>(null);

  const timeAt = (clientX: number): { x: number; t: number } => {
    const rect = ref.current?.getBoundingClientRect();
    if (!rect || rect.width === 0 || duration <= 0) return { x: 0, t: 0 };
    const x = clamp(clientX - rect.left, 0, rect.width);
    return { x, t: (x / rect.width) * duration };
  };

  const down = (e: PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 || duration <= 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    const at = timeAt(e.clientX);
    setDrag(at.t);
    setHover(at);
  };
  const move = (e: PointerEvent<HTMLDivElement>) => {
    const at = timeAt(e.clientX);
    setHover(at);
    if (drag !== null) setDrag(at.t);
  };
  const up = (e: PointerEvent<HTMLDivElement>) => {
    if (drag === null) return;
    const at = timeAt(e.clientX);
    setDrag(null);
    if (e.pointerType !== 'mouse') setHover(null);
    ctl.seek(at.t);
  };
  const key = (e: KeyboardEvent<HTMLDivElement>) => {
    const steps: Record<string, number> = { ArrowLeft: -5, ArrowRight: 5, ArrowDown: -5, ArrowUp: 5, PageDown: -60, PageUp: 60 };
    if (e.key in steps) ctl.skip(steps[e.key]);
    else if (e.key === 'Home') ctl.seek(0);
    else if (e.key === 'End') ctl.seek(duration - 1);
    else return;
    e.preventDefault();
    e.stopPropagation();
  };

  const shown = drag ?? time;
  const pct = (t: number) => (duration > 0 ? `${clamp((t / duration) * 100, 0, 100)}%` : '0%');
  const ticks = chapterTicks(chapters, duration);
  const label = hover ? clock(hover.t) : '';
  const chapter = hover ? chapterAt(chapters, hover.t) : '';

  return (
    <div
      ref={ref}
      className={`lp-scrub${drag !== null ? ' is-dragging' : ''}`}
      role="slider"
      tabIndex={0}
      aria-label="Position"
      aria-valuemin={0}
      aria-valuemax={Math.round(duration)}
      aria-valuenow={Math.round(shown)}
      aria-valuetext={`${clock(shown)} of ${clock(duration)}`}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={() => setDrag(null)}
      onPointerLeave={() => drag === null && setHover(null)}
      onKeyDown={key}
    >
      <div className="lp-scrub-track">
        {!casting &&
          buffered.map(([a, b]) => (
            <i key={`${a}-${b}`} className="lp-scrub-buf" style={{ left: pct(a), width: `calc(${pct(b)} - ${pct(a)})` }} />
          ))}
        <i className="lp-scrub-played" style={{ width: pct(shown) }} />
        {ticks.map((t) => (
          <span key={t.start} className="lp-scrub-tick" style={{ left: `${t.at * 100}%` }} title={t.title} />
        ))}
        <span className="lp-scrub-knob" style={{ left: pct(shown) }} />
      </div>
      {hover && (
        <span className="lp-scrub-label" style={{ left: hover.x }} aria-hidden="true">
          {chapter && <span className="lp-scrub-chapter">{chapter}</span>}
          {label}
        </span>
      )}
    </div>
  );
}
