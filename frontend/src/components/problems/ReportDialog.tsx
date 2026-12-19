/**
 * @file ReportDialog.tsx
 * @description Report a problem from a title page: "What is wrong?" as a dialog (a bottom sheet on a phone) with the
 * same form as the player's. A film reports its file; a series asks which episode, starting at the one asked for (an
 * episode's menu) or else the last one someone watched here. Rules: only episodes with a file can be picked; after
 * sending, a replacement or a plain report closes with a toast and the page reloads, a subtitles report shows the
 * way into the subtitle tools.
 * Used by: components/title/TitleScreen (from the hero's … menu, an episode's menu, a film file's menu).
 */
import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { AdaptiveDialog, Button } from '@frameer/components';
import type { EpisodeView, TitlePage } from '@/api/types';
import { watchOrder } from '@/components/title/playing';
import { shortCode } from '@/lib/format';
import { toast } from '@/stores/toast';
import { ReportFields, SubtitleNext } from './ReportForm';
import { sentMessage, startEpisode, useReport } from './report';
import './problems.css';

interface ReportDialogProps {
  page: TitlePage;
  episodeId?: string;
  onClose: () => void;
  /** After a report that changes the page (a replacement). */
  onSent: () => void;
}

export function ReportDialog({ page, episodeId, onClose, onSent }: ReportDialogProps) {
  const t = page.title;
  const series = t.kind === 'series';
  const episodes = series ? watchOrder(page).filter((e) => e.file_id) : [];
  const [epId, setEpId] = useState(() => (series ? (startEpisode(page, episodeId)?.id ?? '') : ''));
  const ep = episodes.find((e) => e.id === epId) ?? null;
  const fileId = series ? (ep?.file_id ?? '') : (page.files[0]?.id ?? '');
  const name = ep ? `${t.title} ${shortCode(ep.season, ep.number)}` : t.title;
  return (
    <ReportDialogBody page={page} fileId={fileId} episode={ep} episodes={episodes} name={name} onPick={setEpId} onClose={onClose} onSent={onSent} />
  );
}

function ReportDialogBody({
  page,
  fileId,
  episode,
  episodes,
  name,
  onPick,
  onClose,
  onSent,
}: {
  page: TitlePage;
  fileId: string;
  episode: EpisodeView | null;
  episodes: EpisodeView[];
  name: string;
  onPick: (id: string) => void;
  onClose: () => void;
  onSent: () => void;
}) {
  const navigate = useNavigate();
  const r = useReport({ target: { titleId: page.title.id, episodeId: episode?.id, fileId, name }, source: 'title' });
  const submit = async () => {
    const p = await r.send();
    if (!p) return;
    if (p.state === 'replacing') onSent();
    if (p.action === 'subtitles') return;
    toast(sentMessage(p, name));
    onClose();
  };
  const go = (href: string) => {
    onClose();
    void navigate({ href });
  };
  const done = r.sent?.action === 'subtitles';
  return (
    <AdaptiveDialog
      onClose={onClose}
      title="What is wrong?"
      size="md"
      footer={
        done ? undefined : (
          <>
            <Button variant="secondary" size="sm" onClick={onClose}>
              Cancel
            </Button>
            <Button variant="primary" size="sm" onClick={() => void submit()} disabled={!r.canSend || !fileId}>
              {r.busy ? 'Sending…' : 'Send'}
            </Button>
          </>
        )
      }
    >
      <div className="grid gap-4 pb-2">
        {episodes.length > 0 && !done && (
          <label className="pr-group">
            <span className="pr-label">Which episode</span>
            <select className="pr-select" value={episode?.id ?? ''} onChange={(e) => onPick(e.currentTarget.value)}>
              {episodes.map((e) => (
                <option key={e.id} value={e.id}>
                  {shortCode(e.season, e.number)} · {e.name || `Episode ${e.number}`}
                  {e.watched ? ' (watched)' : e.position > 0 ? ' (started)' : ''}
                </option>
              ))}
            </select>
          </label>
        )}
        {!fileId ? (
          <p className="pr-sub">There is no file to report a problem with yet.</p>
        ) : done && r.sent ? (
          <SubtitleNext problem={r.sent} go={go} />
        ) : (
          <ReportFields r={r} />
        )}
      </div>
    </AdaptiveDialog>
  );
}
