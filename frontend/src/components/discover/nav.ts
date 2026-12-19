/**
 * @file nav.ts
 * @description What Discover's pane and chips offer: the views in order (For you, the TMDB lists for the chosen
 * kind, Genres), the household's streaming services as lists, and the followed lists, loaded once per visit.
 * Used by: DiscoverScreen, DiscoverPane.
 */
import type { LineName } from '@frameer/icons';
import { reel } from '@/api/reel';
import type { ListRow } from '@/api/types';
import { LISTS, type DiscoverView, type KindChoice } from './discoverStore';
import { useLoad } from './useLoad';

export interface NavData {
  lists: ListRow[];
  services: { id: number; name: string }[];
}

/** The followed lists and the household's services; either may fail quietly (Discover itself says what is missing). */
export function useNavData(): NavData {
  const nav = useLoad('discover-nav', async () => {
    const [lists, providers] = await Promise.allSettled([reel.lists(), reel.providers()]);
    const services =
      providers.status === 'fulfilled'
        ? providers.value.selected.map((id) => ({ id, name: providers.value.providers.find((p) => p.provider_id === id)?.provider_name ?? `Service ${id}` }))
        : [];
    return { lists: lists.status === 'fulfilled' ? lists.value.lists : [], services };
  });
  return nav.data ?? { lists: [], services: [] };
}

export interface Entry {
  id: string;
  label: string;
  line: LineName;
  view: DiscoverView;
}

/** The views, in pane order, for this kind. */
export function entries(kind: KindChoice, nav: NavData): { main: Entry[]; services: Entry[] } {
  const main: Entry[] = [{ id: 'for-you', label: 'For you', line: 'sparkle', view: { id: 'for-you' } }];
  for (const l of LISTS) {
    if (l.only && kind !== 'all' && kind !== l.only) continue;
    main.push({ id: `list:${l.name}`, label: l.title, line: l.line, view: { id: 'list', name: l.name, title: l.title, note: l.note, kind: l.only } });
  }
  main.push({ id: 'genres', label: 'Genres', line: 'tag', view: { id: 'genres' } });
  const services = nav.services.map<Entry>((s) => ({
    id: `list:provider-${s.id}`,
    label: s.name,
    line: 'monitor',
    view: { id: 'list', name: `provider-${s.id}`, title: `On ${s.name}`, note: `Popular on ${s.name} in your region` },
  }));
  return { main, services };
}

