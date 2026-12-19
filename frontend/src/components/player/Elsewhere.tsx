/**
 * @file Elsewhere.tsx
 * @description The calm screen for a file this device can't play (video is never converted and audio only when the device plays AAC: the server's sentence says why),
 * and the actions it shares with a stream that failed: open the file in VLC or Infuse (they fetch the signed link
 * themselves, valid for 12 hours), copy that link, or cast it (a Chromecast often plays what the browser can't).
 * Rules: links are absolute (`window.location.origin` + the plan's download path); nothing here plays the file.
 * Both end with Report a problem…, which starts the report at Won’t play.
 * Used by: Stage.tsx (unplayable plans and the decode fault overlay).
 */
import { LineIcon } from '@frameer/icons';
import { imageUrl } from '@/api/client';
import type { PlayPlan } from '@/api/types';
import { toast } from '@/stores/toast';
import { usePlayback } from './context';
import { absolute, infuseLink, vlcLink } from './model';
import { ReportButton } from './ReportSheet';
import { usePlayer } from './store';
import './icons';

export function ElsewhereActions({ plan }: { plan: PlayPlan }) {
  const ctl = usePlayback();
  const castPhase = usePlayer((s) => s.cast.phase);
  const link = absolute(plan.download, window.location.origin);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link);
      toast('Link copied. It works for 12 hours.');
    } catch {
      toast.error('The browser did not allow copying. Open the file in VLC or Infuse instead.');
    }
  };
  return (
    <div className="lp-actions">
      {link && (
        <>
          <a className="lp-btn lp-btn-primary" href={vlcLink(link)}>
            <LineIcon name="open" size={18} inherit />
            Open in VLC
          </a>
          <a className="lp-btn" href={infuseLink(link)}>
            <LineIcon name="open" size={18} inherit />
            Open in Infuse
          </a>
          <button type="button" className="lp-btn" onClick={() => void copy()}>
            <LineIcon name="copylink" size={18} inherit />
            Copy link
          </button>
        </>
      )}
      {castPhase !== 'unavailable' && (
        <button type="button" className="lp-btn" onClick={() => void ctl.castButton()} disabled={castPhase === 'connecting'}>
          <LineIcon name="castscreen" size={18} inherit />
          {castPhase === 'connecting' ? 'Connecting…' : 'Cast to a TV'}
        </button>
      )}
      <ReportButton />
    </div>
  );
}

export function Unplayable({ plan }: { plan: PlayPlan }) {
  const backdrop = imageUrl(plan.item.backdrop || plan.item.still, 'w1280');
  return (
    <div className="lp-unplayable">
      {backdrop && <img className="lp-backdrop" src={backdrop} alt="" aria-hidden="true" />}
      <div className="lp-unplayable-card" role="alert">
        <h1 className="lp-unplayable-title">{plan.item.title}</h1>
        {plan.item.subtitle && <p className="lp-unplayable-sub">{plan.item.subtitle}</p>}
        <h2 className="lp-unplayable-head">This file can’t play here</h2>
        <p className="lp-unplayable-reason">{plan.reason}</p>
        <ElsewhereActions plan={plan} />
        <p className="lp-note">VLC and Infuse open the link themselves; it works for 12 hours. Reel never re-encodes, so nothing is converted on the server.</p>
      </div>
    </div>
  );
}
