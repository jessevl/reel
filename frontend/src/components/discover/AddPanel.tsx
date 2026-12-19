/**
 * @file AddPanel.tsx
 * @description The add card of a title's page outside the library. Not in the library: which episodes to follow (series: all, only new ones, or
 * the latest season), the quality profile (the default one chosen), and the one coral action, Add and follow. A
 * film that is not out yet says Reel waits for the digital release. In the library: its state and "Open in your
 * library". The profiles load only when the card shows; without any, the server's default applies.
 * Used by: OutsideTitle.
 */
import { useId, useState } from 'react';
import Button from '@frameer/components/ui/Button';
import Select from '@frameer/components/ui/Select';
import { reel } from '@/api/reel';
import type { Preview } from '@/api/types';
import { StateChip } from '@/components/ui/StateChip';
import { TitleLink } from '@/components/title/links';
import { addAndFollow, type Seasons } from './actions';
import type { ItemView } from './itemStore';
import { LINK_PRIMARY } from './kit';
import { releaseNote } from './model';
import { useLoad } from './useLoad';

const SEASONS: { id: Seasons; label: string; hint: string }[] = [
  { id: 'all', label: 'All episodes', hint: 'Every season, aired and to come' },
  { id: 'future', label: 'Only new episodes', hint: 'From the next episode that airs' },
  { id: 'latest', label: 'Latest season', hint: 'The newest season and what follows' },
];

export function AddPanel({ preview, view }: { preview: Preview; view: ItemView }) {
  const lib = view.library;
  const id = useId();
  if (lib) {
    return (
      <section aria-labelledby={id} className="grid gap-3 rounded-[var(--radius-list,18px)] border border-[var(--line)] bg-[var(--paper-2)] p-4">
        <div className="flex items-center justify-between gap-2">
          <h2 id={id} className="m-0 text-[15px] font-semibold">
            In your library
          </h2>
          <StateChip state={lib.state} progress={lib.progress} />
        </div>
        <TitleLink kind={preview.kind} tmdbId={preview.tmdb_id} id={lib.id} className={LINK_PRIMARY}>
          Open in your library
        </TitleLink>
      </section>
    );
  }
  return <AddForm preview={preview} busy={view.busy} labelId={id} />;
}

function AddForm({ preview, busy, labelId }: { preview: Preview; busy: boolean; labelId: string }) {
  const [seasons, setSeasons] = useState<Seasons>('all');
  const [profile, setProfile] = useState<string | null>(null);
  const profiles = useLoad('profiles', () => reel.profiles());
  const list = profiles.data?.profiles ?? [];
  const chosen = profile ?? list.find((p) => p.is_default)?.id ?? list[0]?.id ?? '';
  const note = releaseNote(preview);

  return (
    <section aria-labelledby={labelId} className="grid gap-3 rounded-[var(--radius-list,18px)] border border-[var(--line)] bg-[var(--paper-2)] p-4">
      <h2 id={labelId} className="m-0 text-[15px] font-semibold">
        Add to your library
      </h2>
      {preview.kind === 'series' && (
        <fieldset className="m-0 grid gap-1 border-0 p-0">
          <legend className="mb-1 p-0 text-[12.5px] font-medium text-[var(--ink-2)]">Follow</legend>
          {SEASONS.map((s) => (
            <label key={s.id} className="flex cursor-pointer items-start gap-2.5 rounded-[10px] px-1.5 py-1 hover:bg-[var(--hover)]">
              <input type="radio" name={`${labelId}-seasons`} value={s.id} checked={seasons === s.id} onChange={() => setSeasons(s.id)} className="mt-1 accent-[var(--coral)]" />
              <span className="grid">
                <span className="text-[13.5px]">{s.label}</span>
                <span className="text-[12px] text-[var(--ink-2)]">{s.hint}</span>
              </span>
            </label>
          ))}
        </fieldset>
      )}
      {list.length > 1 && (
        <div className="grid gap-1">
          <span id={`${labelId}-q`} className="text-[12.5px] font-medium text-[var(--ink-2)]">
            Quality
          </span>
          <Select aria-labelledby={`${labelId}-q`} value={chosen} onChange={setProfile} options={list.map((p) => ({ value: p.id, label: p.is_default ? `${p.name} (default)` : p.name }))} size="sm" fullWidth />
        </div>
      )}
      {note && <p className="m-0 text-[12.5px] text-[var(--ink-2)]">{note}</p>}
      <Button variant="primary" size="sm" disabled={busy} onClick={() => void addAndFollow(preview, { seasons, profileId: chosen || undefined })}>
        {busy ? 'Adding…' : 'Add and follow'}
      </Button>
    </section>
  );
}
