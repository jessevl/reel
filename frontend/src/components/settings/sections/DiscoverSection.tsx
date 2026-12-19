/**
 * @file DiscoverSection.tsx
 * @description Settings › Discover (Frameer's settings kit). For admins: the household's streaming services, a grid of the region's services
 * (TMDB's logos) to tick, and whether Discover hides titles you can already stream. For everyone: the lists the
 * household follows (a public Trakt or TMDB list by its address), each with Add everything (auto-add), Sync and Remove.
 * Rules: each tick saves `discover.providers` at once; the grid shows the chosen services first, then TMDB's order,
 * and can be searched because a region has over a hundred. A list's source is read from its address. Auto-add follows
 * every title on the list; it starts no download until the daily search or a Search on the title. Under the lists, the
 * never-add list (NeverAddCard): titles removed from the library that a list's sync skips. The lists lead with how many
 * are followed and how many titles they hold.
 * Used by: SettingsScreen.
 */
import { useMemo, useState, type FormEvent } from 'react';
import { Link } from '@tanstack/react-router';
import { StatusWord } from '@frameer/components/ui';
import { reel } from '@/api/reel';
import { imageUrl, messageOf } from '@/api/client';
import type { ListRow } from '@/api/types';
import { ago } from '@/lib/format';
import { useIsAdmin } from '@/stores/auth';
import { toast } from '@/stores/toast';
import { FIELD, Group, Note, Row, SAVE_BUTTON, StatTile, StatTiles, StatsGroup, Switch, SwitchRow } from '@frameer/settings';
import { Confirm, Field, FormError, RowButton, RowButtons, Tag } from '../kit';
import { useLoad, useSaving, useSystemSettings } from '../store';
import { NeverAddCard } from './NeverAddCard';

const FIRST_SHOWN = 24;

function Services() {
  const { read, save } = useSystemSettings();
  const providers = useLoad(reel.providers);
  const [query, setQuery] = useState('');
  const [all, setAll] = useState(false);
  const selected = read.nums('discover.providers');

  const ordered = useMemo(() => {
    const list = providers.data?.providers ?? [];
    const chosen = list.filter((p) => selected.includes(p.provider_id));
    const rest = list.filter((p) => !selected.includes(p.provider_id));
    return [...chosen, ...rest];
  }, [providers.data, selected]);
  const q = query.trim().toLowerCase();
  const shown = q ? ordered.filter((p) => p.provider_name.toLowerCase().includes(q)) : all ? ordered : ordered.slice(0, Math.max(FIRST_SHOWN, selected.length));

  const toggle = (id: number) => void save({ 'discover.providers': selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id] });

  return (
    <div className="space-y-6">
      <Group
        title="Our streaming services"
        foot={`Discover marks titles you can already stream, and a title page says where it is on.${providers.data?.region ? ` The services TMDB knows in ${providers.data.region}; the region is set in Services.` : ''}`}
      >
        {providers.error ? <Row line="warning" label={providers.error} /> : null}
        {providers.data ? (
          <div className="space-y-3 px-3.5 py-3 max-sm:px-3">
            <div className="flex items-center gap-3">
              <span className="flex-1 text-[13.5px] text-[var(--ink-2)]">{selected.length ? `${selected.length} chosen` : 'None chosen'}</span>
            </div>
            <input type="search" className={FIELD} placeholder="Search services" aria-label="Search streaming services" value={query} onChange={(e) => setQuery(e.target.value)} />
            <div className="reel-st-providers" role="group" aria-label="Streaming services">
              {shown.map((p) => {
                const on = selected.includes(p.provider_id);
                const logo = imageUrl(p.logo_path, 'w92');
                return (
                  <button key={p.provider_id} type="button" className="reel-st-provider" aria-pressed={on} onClick={() => toggle(p.provider_id)}>
                    {logo ? <img src={logo} alt="" loading="lazy" /> : <span className="ph" aria-hidden="true" />}
                    <span>{p.provider_name}</span>
                  </button>
                );
              })}
            </div>
            {!q && ordered.length > shown.length ? <RowButton onClick={() => setAll(true)}>Show all {ordered.length}</RowButton> : null}
            {q && shown.length === 0 ? <p className="reel-st-hint m-0">No service matches “{query.trim()}”.</p> : null}
          </div>
        ) : null}
        <SwitchRow
          line="hidden"
          label="Hide titles on our services"
          hint="Discover's shelves show what is worth downloading."
          on={read.bool('discover.hide_on_providers', false)}
          onChange={(v) => void save({ 'discover.hide_on_providers': v })}
        />
      </Group>
    </div>
  );
}

function sourceOf(ref: string): 'trakt' | 'tmdb' | null {
  const r = ref.trim().toLowerCase();
  if (r.includes('trakt.tv')) return 'trakt';
  if (r.includes('themoviedb.org') || /^\d+$/.test(r)) return 'tmdb';
  return null;
}

function AddList({ onAdded }: { onAdded: (lists: ListRow[]) => void }) {
  const [ref, setRef] = useState('');
  const [name, setName] = useState('');
  const [autoAdd, setAutoAdd] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [open, setOpen] = useState(false);
  const source = sourceOf(ref);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!source) return setError('Paste the address of a public Trakt list or a TMDB list.');
    setBusy(true);
    setError('');
    try {
      const out = await reel.addList({ name: name.trim(), source, ref: ref.trim(), auto_add: autoAdd });
      onAdded(out.lists);
      setRef('');
      setName('');
      setAutoAdd(false);
      setOpen(false);
      toast('The list was added.');
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Row line="plus" label="Follow a list" hint="A public Trakt list or a TMDB list, by its address." open={open} onOpenChange={setOpen}>
      <form onSubmit={(e) => void submit(e)} className="flex w-full flex-col gap-3" aria-label="Follow a list">
        <Field label="Address" type="url" mono value={ref} onChange={(e) => setRef(e.target.value)} placeholder="https://trakt.tv/users/name/lists/list" hint="A Trakt list needs the Trakt client ID in Services." />
        <Field label="Name (optional)" value={name} onChange={(e) => setName(e.target.value)} placeholder="Weekend films" />
        <div className="flex flex-wrap items-center gap-3">
          <span className="flex flex-1 items-center gap-2 text-[13px]">
            <Switch on={autoAdd} onChange={setAutoAdd} label="Add everything on it to the library" />
            <span aria-hidden="true">Add everything on it to the library</span>
          </span>
          <button type="submit" className={SAVE_BUTTON} disabled={busy || !ref.trim()}>
            {busy ? 'Adding…' : 'Add list'}
          </button>
        </div>
        <FormError>{error}</FormError>
      </form>
    </Row>
  );
}

function Lists() {
  const { data, error, setData } = useLoad(reel.lists);
  const saving = useSaving();
  const [syncing, setSyncing] = useState('');
  const [removing, setRemoving] = useState<ListRow | null>(null);
  const lists = data?.lists ?? [];
  const replace = (l: ListRow) => setData({ lists: lists.map((x) => (x.id === l.id ? l : x)) });

  const sync = async (l: ListRow) => {
    setSyncing(l.id);
    try {
      const out = await reel.syncList(l.id);
      replace(out.list);
      toast(out.list.error ? `${l.name}: ${out.list.error}` : `${l.name} is up to date.`);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setSyncing('');
    }
  };

  const titles = lists.reduce((sum, l) => sum + l.count, 0);
  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      <StatsGroup title="Following" testId="list-stats">
        <StatTiles columns={3} label="Lists at a glance">
          <StatTile line="list" label="Lists" value={data ? lists.length.toLocaleString() : '…'} testId="stat-lists" />
          <StatTile line="videos" label="Titles on them" value={data ? titles.toLocaleString() : '…'} testId="stat-list-titles" />
          <StatTile line="plusbox" label="Adding everything" value={data ? lists.filter((l) => l.auto_add).length.toLocaleString() : '…'} hint="Lists with Add all on" testId="stat-auto-add" />
        </StatTiles>
      </StatsGroup>
      <Group title="Lists" foot="With Add all on, every title on the list is followed as it appears. Following starts no download: the daily search, or Search on a title, does.">
        {data && lists.length === 0 ? <Row line="list" label="No lists yet." hint="A list shows as a shelf in Discover." /> : null}
        {lists.map((l) => (
          <Row
            key={l.id}
            line="list"
            label={
              <>
                <Link to="/lists/$id" params={{ id: l.id }} className="text-[var(--ink)] underline-offset-2 hover:underline">
                  {l.name}
                </Link>
                {l.auto_add ? <Tag>Add all</Tag> : null}
              </>
            }
            hint={
              <span className="whitespace-normal">
                {l.source === 'trakt' ? 'Trakt' : 'TMDB'} · {l.count.toLocaleString()} {l.count === 1 ? 'title' : 'titles'}
                {l.synced_at ? ` · synced ${ago(l.synced_at)}` : ''}
                {l.error ? (
                  <>
                    {' · '}
                    <StatusWord tone="bad">{l.error}</StatusWord>
                  </>
                ) : null}
              </span>
            }
            stack
            control={
              <RowButtons>
                <span className="flex items-center gap-1 text-[12.5px] text-[var(--ink-2)]">
                  <Switch
                    on={l.auto_add}
                    label={`Add everything on ${l.name} to the library`}
                    onChange={async (auto_add) => {
                      const out = await saving(() => reel.updateList(l.id, { auto_add }));
                      if (out) setData(out);
                    }}
                  />
                  <span aria-hidden="true">Add all</span>
                </span>
                <RowButton busy={syncing === l.id} onClick={() => void sync(l)} aria-label={`${syncing === l.id ? 'Syncing' : 'Sync'} ${l.name}`}>
                  {syncing === l.id ? 'Syncing…' : 'Sync'}
                </RowButton>
                <RowButton danger onClick={() => setRemoving(l)} aria-label={`Remove ${l.name}`}>
                  Remove
                </RowButton>
              </RowButtons>
            }
          />
        ))}
        <AddList onAdded={(next) => setData({ lists: next })} />
      </Group>
      <Confirm
        open={removing !== null}
        title={`Remove ${removing?.name ?? ''}?`}
        confirmLabel="Remove"
        onClose={() => setRemoving(null)}
        onConfirm={async () => {
          if (!removing) return;
          await reel.removeList(removing.id);
          setData({ lists: lists.filter((x) => x.id !== removing.id) });
        }}
      >
        <p>Its shelf leaves Discover. Titles it added stay in the library.</p>
      </Confirm>
    </div>
  );
}

export function DiscoverSection() {
  const admin = useIsAdmin();
  return (
    <div className="space-y-6">
      {admin ? <Services /> : null}
      <Lists />
      <NeverAddCard />
    </div>
  );
}
