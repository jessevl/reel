/**
 * @file NeverAddCard.tsx
 * @description Settings › Discover › Never add (Frameer's settings kit rows): the titles a list's sync will not add again. A title removed from the
 * library lands here on its own, so a list that still holds it does not bring it back every night. Remove takes a
 * title off, after which a list may add it again; adding a title by hand takes it off too.
 * Rules: for everyone in the household, like the lists; a removal acts at once (the row leaves, a toast says so, a
 * refusal brings it back with the server's sentence).
 * Used by: DiscoverSection.
 */
import { useState } from 'react';
import { releaseSafety } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { NeverAddEntry } from '@/api/types';
import { ago } from '@/lib/format';
import { toast } from '@/stores/toast';
import { Group, Note, Row } from '@frameer/settings';
import { RowButton } from '../kit';
import { useLoad } from '../store';

function name(n: NeverAddEntry): string {
  return n.year ? `${n.title} (${n.year})` : n.title;
}

export function NeverAddCard() {
  const { data, error, setData, reload } = useLoad(releaseSafety.neverAdd);
  const [busy, setBusy] = useState('');
  const items = data?.never_add ?? [];

  const remove = async (n: NeverAddEntry) => {
    setBusy(n.id);
    setData({ never_add: items.filter((x) => x.id !== n.id) });
    try {
      await releaseSafety.removeNeverAdd(n.id);
      toast(`${name(n)} is off the never-add list. A list may add it again.`);
    } catch (err) {
      toast.error(messageOf(err));
      reload();
    } finally {
      setBusy('');
    }
  };

  return (
    <Group title="Never add" foot={items.length > 0 ? 'Lists skip these when they sync. Adding one to the library by hand takes it off.' : undefined}>
      {error ? <Note role="alert">{error}</Note> : null}
      {data && items.length === 0 ? <Row line="hidden" label="Nothing here." hint="A title removed from the library lands here, so a list does not add it again." /> : null}
      {items.map((n) => (
        <Row
          key={n.id}
          line={n.kind === 'film' ? 'film' : 'videos'}
          label={name(n)}
          hint={`${n.kind === 'film' ? 'Film' : 'Series'}${n.reason ? ` · ${n.reason.replace(/\.$/, '')}` : ''}${n.added_at ? ` ${ago(n.added_at)}` : ''}`}
          control={
            <RowButton busy={busy === n.id} onClick={() => void remove(n)} aria-label={`Remove ${name(n)}`}>
              Remove
            </RowButton>
          }
        />
      ))}
    </Group>
  );
}
