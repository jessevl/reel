/**
 * @file TitleExtras.tsx
 * @description What TMDB says around a title: where it streams in the household's region (with the link to the
 * full list) and titles like it (posters that open their page, where they can be added). The cast is People.tsx.
 * Used by: TitleScreen.
 */
import type { Extra } from '@/api/types';
import { imageUrl } from '@/api/client';
import { Poster } from '@/components/ui/Poster';
import { Row } from '@/components/ui/Bar';
import { Shelf } from '@/components/ui/Shelf';

export function WhereToWatch({ extra }: { extra: Extra }) {
  const providers = extra.providers ?? [];
  if (providers.length === 0) return null;
  return (
    <Row
      title="Where to watch"
      note={
        extra.providers_link ? (
          <a className="ti-link" href={extra.providers_link} target="_blank" rel="noreferrer noopener">
            All options on TMDB
          </a>
        ) : undefined
      }
    >
      <ul className="ti-providers">
        {providers.map((p) => (
          <li key={p.id}>
            {p.logo ? <img src={imageUrl(p.logo, 'w92')} alt="" width={28} height={28} loading="lazy" /> : null}
            <span>{p.name}</span>
          </li>
        ))}
      </ul>
    </Row>
  );
}

export function Recommendations({ extra }: { extra: Extra }) {
  const list = extra.recommendations ?? [];
  if (list.length === 0) return null;
  return (
    <Row title="More like this">
      <Shelf label="More like this">
        {list.slice(0, 20).map((s) => (
          <Poster key={`${s.kind}-${s.tmdb_id}`} title={s.title} poster={s.poster} kind={s.kind} tmdbId={s.tmdb_id} id={s.library?.id} state={s.library?.state} progress={s.library?.progress} sub={[s.year || '', s.rating > 0 ? `★ ${s.rating.toFixed(1)}` : ''].filter(Boolean).join(' · ')} />
        ))}
      </Shelf>
    </Row>
  );
}
