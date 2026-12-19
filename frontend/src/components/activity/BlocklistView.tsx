/**
 * @file BlocklistView.tsx
 * @description The releases Reel will not grab again: each failed or hand-removed release with its title, the reason,
 * the indexer and the date, and Remove from blocklist for one that deserves another try (a repaired upload, a mistake).
 *
 * Rules: removing acts at once and the row leaves the list before the server answers (it comes back with the error if
 * the server refuses). There is no Undo: the API cannot put a release back on the list, so the toast only confirms.
 * Used by: ActivityScreen (the Blocklist segment).
 */
import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Button } from '@frameer/components';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { BlockedRelease } from '@/api/types';
import { Empty, Loading } from '@/components/ui/Empty';
import { day } from '@/lib/format';
import { toast } from '@/stores/toast';
import { fullTime, localDay } from './words';

export function BlocklistView() {
  const [rows, setRows] = useState<BlockedRelease[] | null>(null);
  const [failed, setFailed] = useState('');

  useEffect(() => {
    let alive = true;
    reel
      .blocklist()
      .then(({ blocklist }) => alive && setRows(blocklist))
      .catch((err: unknown) => alive && setFailed(messageOf(err)));
    return () => {
      alive = false;
    };
  }, []);

  const unblock = async (b: BlockedRelease) => {
    setRows((r) => r?.filter((x) => x.id !== b.id) ?? r);
    try {
      await reel.unblock(b.id);
      toast(`${b.release_name} can be grabbed again.`);
    } catch (err) {
      setRows((r) => (r ? [...r, b].sort((x, y) => y.at.localeCompare(x.at)) : r));
      toast.error(messageOf(err));
    }
  };

  if (rows === null) {
    if (failed) return <Empty picture="error" icon="warning" title="The blocklist did not load">{failed}</Empty>;
    return <Loading label="Loading the blocklist…" shape="rows" />;
  }
  if (rows.length === 0) {
    return (
      <Empty picture="blocklist" icon="shield" title="Nothing on the blocklist">
        A release that fails or that you remove and replace lands here, so Reel does not grab it again.
      </Empty>
    );
  }

  return (
    <section aria-label="Blocklist">
      <div className="reel-row-head">
        <h2>Blocklist</h2>
        <p>
          {rows.length} {rows.length === 1 ? 'release' : 'releases'} Reel will not grab again
        </p>
      </div>
      <ul className="reel-list m-0 list-none p-0">
        {rows.map((b) => (
          <li key={b.id} className="flex flex-wrap items-start gap-x-3 gap-y-2 px-3.5 py-2.5">
            <div className="grid min-w-0 flex-1 basis-[280px] gap-0.5">
              <div className="reel-mono break-all text-[12.5px] text-[var(--ink)]">{b.release_name}</div>
              <div className="text-[12.5px] text-[var(--ink-2)]">
                {b.title_id && b.title ? (
                  <Link to="/title/$id" params={{ id: b.title_id }} className="font-medium text-[var(--ink)] underline-offset-2 hover:underline">
                    {b.title}
                  </Link>
                ) : (
                  b.title || 'A title no longer in the library'
                )}
                {b.indexer && <> · {b.indexer}</>}
                {b.at && (
                  <>
                    {' · '}
                    <time dateTime={b.at} title={fullTime(b.at)}>
                      {day(localDay(b.at))}
                    </time>
                  </>
                )}
              </div>
              {b.reason && <p className="m-0 text-[13px] text-[var(--ink)]">{b.reason}</p>}
            </div>
            <Button size="sm" variant="secondary" onClick={() => void unblock(b)} aria-label={`Remove ${b.release_name} from the blocklist`}>
              Remove from blocklist
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}
