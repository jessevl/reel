/**
 * @file ReportSheet.tsx
 * @description Report a problem from the player: the flag in the controls (or Report a problem… on a fault card)
 * opens "What is wrong?" as a side sheet over the picture on the desktop and a bottom sheet on a phone. What the
 * player knows goes in by itself (where it is, how it plays, the audio and subtitle tracks, a fault), and a fault
 * picks Won’t play before anyone taps. Rules: opening it pauses; it is the player's 'report' panel, so Escape closes
 * it and the controls stay while it is open, but a tap on the picture does not (typed words would be lost); after a
 * subtitles report it offers the timing popover (`?timing=1` on this player) and the title's subtitle chooser.
 * Used by: Stage.tsx (the sheet), Controls.tsx and the fault cards (ReportButton).
 */
import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { MobileSheet } from '@frameer/components';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import type { PlayPlan, ProblemKind } from '@/api/types';
import { ReportFields, SubtitleNext } from '@/components/problems/ReportForm';
import { sentMessage, useReport, type ReportSetup } from '@/components/problems/report';
import { clock } from '@/lib/format';
import { toast } from '@/stores/toast';
import { useOpenReport } from './openReport';
import { usePlayer, type PlayerState } from './store';
import './icons';

/** "Report a problem…" on the cards that say something went wrong. */
export function ReportButton() {
  const open = useOpenReport();
  const plan = usePlayer((s) => s.plan);
  if (!plan) return null;
  return (
    <button type="button" className="lp-btn" onClick={open}>
      <LineIcon name="flag" size={18} inherit />
      Report a problem…
    </button>
  );
}

function how(plan: PlayPlan, s: PlayerState): string {
  if (s.cast.phase === 'casting') return `cast to ${s.cast.device || 'a Chromecast'}`;
  if (plan.method === 'direct') return 'direct play';
  if (plan.method === 'remux') return plan.audio_convert ? 'repackaged as HLS, audio converted to AAC' : 'repackaged as HLS';
  return 'can’t play here';
}

/** What the player knew when the sheet opened: for the report's context, the note and the kind to start with. */
function snapshot(plan: PlayPlan, s: PlayerState, device: string) {
  const audio = plan.audio.find((a) => a.stream === s.audioStream) ?? plan.audio.find((a) => a.selected) ?? null;
  const sub = plan.subtitles.find((t) => t.id === s.subtitle) ?? null;
  const context: Record<string, unknown> = {
    position: Math.round(s.time),
    duration: Math.round(s.duration),
    method: plan.method,
    engine: s.engine,
    device,
    casting: s.cast.phase === 'casting' ? s.cast.device || 'Chromecast' : undefined,
    video: plan.video,
    reason: plan.reason,
    audio: audio ? { stream: audio.stream, label: audio.label, language: audio.language } : null,
    audio_tracks: plan.audio.map((a) => a.label),
    subtitle: sub ? { id: sub.id, label: sub.label, language: sub.language } : null,
    subtitle_tracks: plan.subtitles.map((t) => t.label),
    fault: s.fault?.message,
    decode: s.fault?.decode,
    error: s.status === 'error' ? s.error : undefined,
  };
  let seen = '';
  let start: { kind: ProblemKind; detail?: string } | undefined;
  if (plan.method === 'unplayable') {
    seen = `The player could not play it here. ${plan.reason}`;
    start = { kind: 'playback', detail: 'wont_start' };
  } else if (s.status === 'error') {
    seen = `The player could not start. ${s.error ?? ''}`.trim();
    start = { kind: 'playback', detail: 'wont_start' };
  } else if (s.fault) {
    seen = `The player stopped. ${s.fault.message}`;
    start = { kind: 'playback', detail: s.started ? 'stops' : 'wont_start' };
  }
  return { context, seen, start, how: how(plan, s), at: s.time };
}

export function ReportSheet({ plan, device }: { plan: PlayPlan; device: string }) {
  const phone = useIsMobile();
  const navigate = useNavigate();
  const [snap] = useState(() => snapshot(plan, usePlayer.getState(), device));
  const item = plan.item;
  const code = item.episode_id ? item.subtitle.split(' · ')[0] : '';
  const name = code ? `${item.title} ${code}` : item.title;
  const paused = usePlayer((s) => s.paused);
  const setup: ReportSetup = {
    target: { titleId: item.title_id, episodeId: item.episode_id || undefined, fileId: item.file_id, name },
    source: 'player',
    context: () => snap.context,
    start: snap.start,
    seen: snap.seen,
    how: snap.how,
  };
  const r = useReport(setup);
  const close = () => usePlayer.getState().setPanel(null);
  const submit = async () => {
    const p = await r.send();
    if (!p || p.action === 'subtitles') return;
    toast(sentMessage(p, name));
    close();
  };
  const go = (href: string) => {
    close();
    void navigate({ href });
  };
  const where = snap.at > 0 ? `${paused ? 'paused at' : 'at'} ${clock(snap.at)}` : '';
  const sub = [name, where].filter(Boolean).join(' · ');

  if (phone) {
    return (
      <MobileSheet isOpen onClose={close} title="What is wrong?" maxHeight="88vh">
        <div className="pr-phone" data-player-sheet>
          <p className="pr-sub">{sub}</p>
          {r.sent?.action === 'subtitles' ? (
            <SubtitleNext problem={r.sent} go={go} />
          ) : (
            <>
              <ReportFields r={r} compact />
              <button type="button" className="pr-btn primary block" disabled={!r.canSend} onClick={() => void submit()}>
                {r.busy ? 'Sending…' : 'Send'}
              </button>
            </>
          )}
        </div>
      </MobileSheet>
    );
  }

  return (
    <aside className="pr-sheet" role="dialog" aria-modal="false" aria-labelledby="pr-sheet-title" data-player-sheet>
      <div className="pr-sheet-head">
        <div>
          <h2 id="pr-sheet-title">What is wrong?</h2>
          <p className="pr-sub">{sub}</p>
        </div>
        <button type="button" className="pr-close" aria-label="Close" onClick={close}>
          <LineIcon name="close" size={18} inherit />
        </button>
      </div>
      <div className="pr-sheet-body">{r.sent?.action === 'subtitles' ? <SubtitleNext problem={r.sent} go={go} /> : <ReportFields r={r} />}</div>
      {r.sent?.action !== 'subtitles' && (
        <div className="pr-sheet-foot">
          <button type="button" className="pr-btn" onClick={close}>
            Cancel
          </button>
          <button type="button" className="pr-btn primary" disabled={!r.canSend} onClick={() => void submit()}>
            {r.busy ? 'Sending…' : 'Send'}
          </button>
        </div>
      )}
    </aside>
  );
}
