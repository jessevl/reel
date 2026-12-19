/**
 * @file LeftoverRows.tsx
 * @description "Left in downloads" on Activity › Downloads (admins): downloads whose files Reel could not place in the
 * library, and stray folders in SABnzbd's complete folder that nothing owns. Each row shows what it is (poster and
 * episodes for a download, a folder tile for a stray), its size and age, the reason per file (three, then "and N
 * more") and the actions: Match by hand (opens Settings › Import files on that folder), Try the import again (a
 * download only) and Delete files (asks first; the files go at once).
 * Rules: rows only draw and call back; ActivityScreen does the requests and the toast. A phone shows the same row
 * stacked, with the actions under the text.
 * Used by: ActivityScreen.
 */
import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { Button } from '@frameer/components';
import type { Leftover } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { ago, bytes } from '@/lib/format';
import { Confirm } from '@/components/settings/kit';
import { fullTime, episodesLabel } from './words';
import { baseName, deleteQuestion, reasonsToShow } from './leftovers';

export interface LeftoverActions {
  matchByHand: (l: Leftover) => void;
  retry: (l: Leftover) => void;
  /** Deletes at once; the row has asked already. Rejects with the server's sentence. */
  remove: (l: Leftover) => Promise<void>;
}

export function LeftoverRow({ l, actions }: { l: Leftover; actions: LeftoverActions }) {
  const [asking, setAsking] = useState(false);
  const [all, setAll] = useState(false);
  const { shown, more } = reasonsToShow(l.files, all);
  const name = l.kind === 'grab' ? l.title || l.release_name || l.name : l.name;
  const eps = episodesLabel(l.episodes);
  return (
    <li className="reel-leftover flex flex-col gap-2 px-3.5 py-3 sm:flex-row sm:items-start sm:gap-3">
      <div className="flex min-w-0 flex-1 items-start gap-3">
        {l.kind === 'grab' ? (
          <div className="w-[40px] flex-none">
            <Picture path={l.poster ?? ''} size="w92" alt="" fallback="" />
          </div>
        ) : (
          <div className="grid h-[40px] w-[40px] flex-none place-items-center rounded-[10px] bg-[var(--hover)] text-[var(--ink-2)]" aria-hidden>
            <LineIcon name="folder" size={22} inherit />
          </div>
        )}
        <div className="grid min-w-0 flex-1 gap-1">
          {l.kind === 'grab' && l.title_id ? (
            <Link to="/title/$id" params={{ id: l.title_id }} className="min-w-0 truncate font-[560] text-[14px] text-[var(--ink)] underline-offset-2 hover:underline">
              {eps ? `${name} · ${eps}` : name}
            </Link>
          ) : (
            <span className="min-w-0 truncate font-[560] text-[14px] text-[var(--ink)]">{eps ? `${name} · ${eps}` : name}</span>
          )}
          <div className="reel-mono truncate text-[12px] text-[var(--ink-2)]" title={l.path}>
            {l.kind === 'grab' ? l.release_name || l.name : l.has_video ? 'Holds video files nobody owns' : 'Holds no video files'}
          </div>
          <div className="text-[12.5px] text-[var(--ink-2)]">
            {bytes(l.size)}
            {l.at && ago(l.at) && (
              <>
                {' · '}
                <time dateTime={l.at} title={fullTime(l.at)}>
                  {ago(l.at)}
                </time>
              </>
            )}
          </div>
          {shown.length > 0 && (
            <ul className="m-0 mt-0.5 grid list-none gap-0.5 p-0 text-[12.5px] text-[var(--ink)]">
              {shown.map((f) => (
                <li key={f.path} className="min-w-0">
                  <span className="reel-mono break-all text-[12px]">{baseName(f.path)}</span>
                  {f.reason && <span className="text-[var(--ink-2)]">{`: ${f.reason}`}</span>}
                </li>
              ))}
              {more > 0 && (
                <li>
                  <button type="button" className="font-medium text-[var(--coral-ink)]" onClick={() => setAll(true)}>
                    and {more} more
                  </button>
                </li>
              )}
            </ul>
          )}
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2 sm:flex-none sm:justify-end">
        <Button size="sm" variant="primary" onClick={() => actions.matchByHand(l)} icon={<LineIcon name="open" size={16} inherit />}>
          Match by hand
        </Button>
        {l.kind === 'grab' && (
          <Button size="sm" variant="secondary" onClick={() => actions.retry(l)} icon={<LineIcon name="refresh" size={16} inherit />}>
            Try the import again
          </Button>
        )}
        <Button size="sm" variant="secondary" onClick={() => setAsking(true)} icon={<LineIcon name="close" size={16} inherit />}>
          Delete files
        </Button>
      </div>
      <Confirm
        open={asking}
        title="Delete files?"
        confirmLabel="Delete files"
        onConfirm={() => actions.remove(l)}
        onClose={() => setAsking(false)}
      >
        {deleteQuestion(l)}
      </Confirm>
    </li>
  );
}
