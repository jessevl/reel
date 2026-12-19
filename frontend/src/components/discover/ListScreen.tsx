/**
 * @file ListScreen.tsx
 * @description A followed Trakt or TMDB list (/lists/$id): its titles with their state in the library, when it was
 * last read and any error from that, Sync now, and the switch that adds and follows new titles on the list by
 * itself. Turning the switch on makes the server read the list and add what is new straight away. Adding and
 * removing lists is in Settings › Discover.
 * Used by: routes/_app.lists.$id.
 */
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { useIsMobile } from '@frameer/shell';
import Button from '@frameer/components/ui/Button';
import Toggle from '@frameer/components/ui/Toggle';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { DiscoverItem, ListRow } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { ago } from '@/lib/format';
import { toast } from '@/stores/toast';
import { DiscoverPoster } from './DiscoverPoster';
import { resetPatches, useWhere } from './itemStore';
import { itemKey, plural, DISCOVER } from './kit';
import { ErrorState } from './parts';
import { useLoad } from './useLoad';

function sourceLink(list: ListRow): string | null {
  if (list.source === 'trakt') return /^https?:\/\//.test(list.ref) ? list.ref : null;
  return /^\d+$/.test(list.ref) ? `https://www.themoviedb.org/list/${list.ref}` : null;
}

export function ListScreen({ id }: { id: string }) {
  const phone = useIsMobile();
  const data = useLoad(`list:${id}`, async () => {
    const res = await reel.listItems(id);
    resetPatches();
    return res;
  });
  const [syncing, setSyncing] = useState(false);
  const [saving, setSaving] = useState(false);
  useWhere(data.data?.items);

  const sync = async () => {
    setSyncing(true);
    try {
      const res = await reel.syncList(id);
      resetPatches();
      data.mutate(() => res);
      toast(`Synced. ${plural(res.items.length, 'title')} on this list.`);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setSyncing(false);
    }
  };

  const setAutoAdd = async (on: boolean) => {
    setSaving(true);
    try {
      const res = await reel.updateList(id, { auto_add: on });
      const row = res.lists.find((l) => l.id === id);
      data.mutate((d) => ({ ...d, list: row ?? { ...d.list, auto_add: on } }));
      toast(on ? 'New titles on this list will be added and followed.' : 'Titles on this list are no longer added by themselves.');
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setSaving(false);
    }
  };

  if (data.loading && !data.data)
    return (
      <Page title="List">
        <Loading shape="grid" />
      </Page>
    );
  if (!data.data)
    return (
      <Page title="List">
        <ErrorState error={data.error} onRetry={data.reload} />
      </Page>
    );

  const { list, items } = data.data;
  const link = sourceLink(list);
  const syncButton = (
    <Button variant="secondary" size="sm" disabled={syncing} onClick={() => void sync()} icon={<LineIcon name="refresh" size={15} inherit />}>
      {syncing ? 'Syncing…' : 'Sync now'}
    </Button>
  );

  return (
    <Page
      title={list.name}
      count={plural(list.count, 'title')}
      actions={syncButton}
      parent={DISCOVER}
      statusRight={list.synced_at ? `Read ${ago(list.synced_at)}` : 'Not read yet'}
    >
      <div className="grid gap-3">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-[13px] text-[var(--ink-2)]">
          <span>
            {list.source === 'trakt' ? 'Trakt list' : 'TMDB list'}
            {phone && list.synced_at ? ` · read ${ago(list.synced_at)}` : ''}
          </span>
          {link && (
            <a href={link} target="_blank" rel="noreferrer noopener" className="text-[var(--coral-ink)] hover:underline">
              Open on {list.source === 'trakt' ? 'Trakt' : 'TMDB'}
            </a>
          )}
          <Link to="/settings/$section" params={{ section: 'discover' }} className="hover:underline">
            Manage lists in Settings
          </Link>
        </div>
        <div className="flex items-center justify-between gap-4 rounded-[var(--radius-list,18px)] border border-[var(--line)] bg-[var(--paper-2)] px-4 py-3">
          <div className="grid">
            <span className="text-[14px] font-medium">
              Add new titles automatically
            </span>
            <span className="text-[12.5px] text-[var(--ink-2)]">Reel reads the list every day and adds and follows what is new on it.</span>
          </div>
          <Toggle checked={list.auto_add} disabled={saving} onChange={(on) => void setAutoAdd(on)} label="Add new titles automatically" />
        </div>
        {list.error && (
          <p role="alert" className="m-0 rounded-[12px] bg-[var(--reel-bad-soft)] px-3 py-2 text-[13px] text-[var(--reel-bad)]">
            The last sync failed: {list.error}
          </p>
        )}
      </div>
      <ListGridBody items={items} />
    </Page>
  );
}

function ListGridBody({ items }: { items: DiscoverItem[] }) {
  if (items.length === 0)
    return (
      <Empty picture="list" icon="list" title="No titles yet">
        This list has no titles Reel can show, or it was not read yet. Try Sync now.
      </Empty>
    );
  return (
    <div className="reel-grid">
      {items.map((it) => (
        <DiscoverPoster key={itemKey(it)} item={it} keepServices />
      ))}
    </div>
  );
}
