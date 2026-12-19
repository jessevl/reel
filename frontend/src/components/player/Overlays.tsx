/**
 * @file Overlays.tsx
 * @description What sits over the picture: the resume question ("Resume from 31:42 / Start over"), the Up next card
 * with its 12 s countdown, the buffering ring, a stream fault with its way out, and the cards that say the picture
 * is elsewhere ("Playing on Living room", AirPlay). Rules: Up next counts down only while playing (or after the end)
 * and navigates by itself only when the person's `player.autoplay_next` is not switched off; Cancel hides it for this
 * episode. Copy is plain and calm: say what is happening and what can be done.
 * Used by: Stage.tsx.
 */
import { LineIcon } from '@frameer/icons';
import { useEffect, useState } from 'react';
import { imageUrl } from '@/api/client';
import type { PlayItem } from '@/api/types';
import { clock } from '@/lib/format';
import { usePlayback } from './context';
import { ElsewhereActions } from './Elsewhere';
import { ReportButton } from './ReportSheet';
import { UP_NEXT_COUNTDOWN, upNextDue } from './model';
import { usePlayer } from './store';
import './icons';

export function ResumePrompt() {
  const ctl = usePlayback();
  const at = usePlayer((s) => s.resumeAt);
  if (at === null) return null;
  return (
    <div className="lp-center-card" role="dialog" aria-label="Resume">
      <button type="button" className="lp-btn lp-btn-primary" onClick={() => ctl.resume()} autoFocus>
        <LineIcon name="play" size={18} inherit />
        Resume from {clock(at)}
      </button>
      <button type="button" className="lp-btn" onClick={() => ctl.startOver()}>
        <LineIcon name="restore" size={18} inherit />
        Start over
      </button>
    </div>
  );
}

export function Busy() {
  const waiting = usePlayer((s) => s.waiting || s.status === 'loading');
  const resume = usePlayer((s) => s.resumeAt !== null);
  if (!waiting || resume) return null;
  return <div className="lp-spinner" role="status" aria-label="Loading" />;
}

export function FaultCard({ onBack }: { onBack: () => void }) {
  const ctl = usePlayback();
  const fault = usePlayer((s) => s.fault);
  const plan = usePlayer((s) => s.plan);
  if (!fault || !plan) return null;
  return (
    <div className="lp-center-card lp-fault" role="alert">
      <p>{fault.message}</p>
      {fault.decode ? (
        <ElsewhereActions plan={plan} />
      ) : (
        <div className="lp-actions">
          <button type="button" className="lp-btn lp-btn-primary" onClick={() => ctl.retry()}>
            <LineIcon name="refresh" size={18} inherit />
            Try again
          </button>
          <button type="button" className="lp-btn" onClick={onBack}>
            Back to the title
          </button>
          <ReportButton />
        </div>
      )}
    </div>
  );
}

export function CastCard() {
  const ctl = usePlayback();
  const cast = usePlayer((s) => s.cast);
  const ended = usePlayer((s) => s.ended);
  const plan = usePlayer((s) => s.plan);
  if (cast.phase !== 'casting' && !(cast.phase === 'connecting' && plan)) return null;
  const backdrop = imageUrl(plan?.item.backdrop || plan?.item.still, 'w1280');
  const tv = cast.kind === 'tv';
  const where = cast.device || (tv ? 'the TV' : 'the Chromecast');
  return (
    <div className="lp-elsewhere">
      {backdrop && <img className="lp-backdrop" src={backdrop} alt="" aria-hidden="true" />}
      <div className="lp-elsewhere-text" role="status">
        <LineIcon name={tv ? 'tvplay' : 'castscreen'} size={40} inherit />
        <b>{cast.phase === 'connecting' ? `Connecting to ${where}…` : ended ? `Finished on ${where}` : `Playing on ${where}`}</b>
        {cast.phase === 'casting' && (
          <>
            <span>{tv ? 'The controls below drive the TV. It keeps playing, and saving your place, when you leave this page.' : 'The controls below drive the TV. Progress is saved as it plays.'}</span>
            <button type="button" className="lp-btn" onClick={() => ctl.stopCasting()}>
              {tv ? 'Stop playing on the TV' : 'Stop casting'}
            </button>
          </>
        )}
      </div>
    </div>
  );
}

export function AirPlayCard() {
  const active = usePlayer((s) => s.airplay.active);
  if (!active) return null;
  return (
    <div className="lp-elsewhere-text lp-airplay" role="status">
      <LineIcon name="airplay" size={40} inherit />
      <b>Playing on AirPlay</b>
      <span>Use the controls here or on the Apple TV remote.</span>
    </div>
  );
}

export function UpNext({ autoplay, onGo }: { autoplay: boolean; onGo: (next: PlayItem) => void }) {
  const plan = usePlayer((s) => (s.cast.phase === 'casting' ? s.cast.plan : s.plan));
  const time = usePlayer((s) => s.time);
  const duration = usePlayer((s) => s.duration);
  const ended = usePlayer((s) => s.ended);
  const [dismissed, setDismissed] = useState<string | null>(null);
  const next = plan?.next ?? null;
  if (!next || !upNextDue(time, duration, ended, true) || dismissed === next.file_id) return null;
  return <UpNextCard key={next.file_id} next={next} autoplay={autoplay} onGo={onGo} onCancel={() => setDismissed(next.file_id)} />;
}

function UpNextCard({ next, autoplay, onGo, onCancel }: { next: PlayItem; autoplay: boolean; onGo: (next: PlayItem) => void; onCancel: () => void }) {
  const paused = usePlayer((s) => s.paused && !s.ended);
  const [left, setLeft] = useState(UP_NEXT_COUNTDOWN);
  useEffect(() => {
    if (!autoplay || paused) return;
    const id = window.setInterval(() => setLeft((n) => Math.max(0, n - 1)), 1000);
    return () => window.clearInterval(id);
  }, [autoplay, paused]);
  useEffect(() => {
    if (autoplay && left <= 0) onGo(next);
  }, [autoplay, left, next, onGo]);
  const still = imageUrl(next.still || next.backdrop, 'w300');
  return (
    <aside className="lp-upnext" aria-label="Up next">
      {still ? <img className="lp-upnext-pic" src={still} alt="" /> : <span className="lp-upnext-pic" aria-hidden="true" />}
      <div className="lp-upnext-text">
        <span className="lp-upnext-when" aria-live="polite">
          {autoplay ? (paused ? 'Up next' : `Up next in ${left} s`) : 'Up next'}
        </span>
        <b>{next.subtitle || next.title}</b>
        <div className="lp-upnext-actions">
          <button type="button" className="lp-btn lp-btn-primary lp-btn-small" onClick={() => onGo(next)}>
            <LineIcon name="play" size={16} inherit />
            Play now
          </button>
          <button type="button" className="lp-btn lp-btn-small" onClick={onCancel}>
            Cancel
          </button>
        </div>
      </div>
    </aside>
  );
}

export function SeekFlash({ side, n }: { side: 'left' | 'right'; n: number }) {
  return (
    <div key={n} className={`lp-flash lp-flash-${side}`} aria-hidden="true">
      <LineIcon name={side === 'left' ? 'replay10' : 'forward10'} size={28} inherit />
      <span>{side === 'left' ? '−10 s' : '+10 s'}</span>
    </div>
  );
}
