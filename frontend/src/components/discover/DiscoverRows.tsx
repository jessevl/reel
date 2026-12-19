/**
 * @file DiscoverRows.tsx
 * @description Discover's rows that are not posters: Finish the collection (a card per TMDB collection the library has
 * part of: its parts as small posters, a check on those in the library, one sentence on what is missing, and "Add the
 * rest", which adds and follows every missing part; a part not out yet is followed and fetched once it is out
 * digitally) and By decade (tiles that open the best rated titles of each decade).
 * Used by: DiscoverScreen.
 */
import { LineIcon } from '@frameer/icons';
import { imageUrl } from '@/api/client';
import type { CollectionCard, DecadeTile, DiscoverItem, Shelf } from '@/api/types';
import { Row } from '@/components/ui/Bar';
import { Picture } from '@/components/ui/Picture';
import { TitleLink } from '@/components/title/links';
import { day } from '@/lib/format';
import { addAll } from './actions';
import { useItems } from './itemStore';
import { itemKey } from './kit';
import './discover.css';

const today = () => new Date().toISOString().slice(0, 10);

function list(titles: string[]): string {
  if (titles.length <= 1) return titles[0] ?? '';
  return `${titles.slice(0, -1).join(', ')} and ${titles[titles.length - 1]}`;
}

function Collection({ c }: { c: CollectionCard }) {
  // Parts added from here (or anywhere) since the shelf loaded count as had.
  const patches = useItems((s) => s.patches);
  const inLibrary = (p: DiscoverItem) => {
    const patch = patches[itemKey(p)];
    return patch?.library !== undefined ? !!patch.library : !!p.library;
  };
  const busy = c.parts.some((p) => patches[itemKey(p)]?.busy);
  const missing = c.parts.filter((p) => !inLibrary(p));
  const have = c.parts.length - missing.length;
  const coming = missing.filter((p) => p.date && p.date > today());
  const out = missing.filter((p) => !coming.includes(p));
  let note: string;
  if (missing.length === 0) note = 'Every part is in your library now.';
  else if (out.length === 0) note = `${list(coming.map((p) => p.title))} ${coming.length === 1 ? 'comes' : 'come'} out ${day(coming[0].date)}; Reel fetches it once it is out digitally.`;
  else note = `${have} of ${c.parts.length} in your library: ${list(out.map((p) => (p.year ? `${p.title} (${p.year})` : p.title)))} ${out.length === 1 ? 'is' : 'are'} missing.`;
  return (
    <li className="dc-col">
      <div className="dc-col-parts">
        {c.parts.map((p) => (
          <TitleLink key={p.tmdb_id} kind="film" tmdbId={p.tmdb_id} className={`dc-col-part${inLibrary(p) ? ' have' : ''}`} title={p.title}>
            <Picture path={p.poster} size="w154" alt={p.title} fallback={p.title} />
            {inLibrary(p) && (
              <span className="dc-col-check" aria-label="In your library">
                <LineIcon name="check" size={11} inherit />
              </span>
            )}
          </TitleLink>
        ))}
      </div>
      <div className="dc-col-text">
        <h3>{c.name}</h3>
        <p>{note}</p>
        {missing.length > 0 && (
          <button type="button" className="dc-col-add" disabled={busy} onClick={() => void addAll(missing)}>
            <LineIcon name="plus" size={14} inherit />
            {busy ? 'Adding…' : missing.length === 1 ? `Add ${missing[0].title}` : 'Add the rest'}
          </button>
        )}
      </div>
    </li>
  );
}

export function CollectionsRow({ shelf }: { shelf: Shelf }) {
  const cards = shelf.collections ?? [];
  if (cards.length === 0) return null;
  return (
    <Row title={shelf.title} note={shelf.reason}>
      <ul className="dc-cols">
        {cards.map((c) => (
          <Collection key={c.id} c={c} />
        ))}
      </ul>
    </Row>
  );
}

export function DecadesRow({ shelf, onPick }: { shelf: Shelf; onPick: (d: DecadeTile) => void }) {
  const tiles = shelf.decades ?? [];
  if (tiles.length === 0) return null;
  return (
    <Row title={shelf.title}>
      <ul className="dc-decades">
        {tiles.map((d) => (
          <li key={d.year}>
            <button type="button" className="dc-decade" onClick={() => onPick(d)} aria-label={`The best rated of the ${d.label}`}>
              {d.backdrop && <img src={imageUrl(d.backdrop, 'w780')} alt="" loading="lazy" decoding="async" />}
              <span className="dc-decade-scrim" aria-hidden="true" />
              <span className="dc-decade-text">
                <span className="dc-decade-label">{d.label}</span>
                <span className="dc-decade-sub">Best rated of the decade</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </Row>
  );
}
