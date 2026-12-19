/**
 * @file People.tsx
 * @description A title's cast as a row of faces, each a link to the person's page, with the creators or directors on
 * the right; "See all" opens the whole cast and the crew worth naming (creators, directors, writers, producers) in a
 * dialog, every name again a link. The row works from the library's own copy (the first 15) until TMDB's whole cast
 * has arrived.
 * Used by: TitleScreen, OutsideTitle.
 */
import { useState } from 'react';
import { Modal } from '@frameer/components';
import type { CastMember, CrewMember } from '@/api/types';
import { Row } from '@/components/ui/Bar';
import { Picture } from '@/components/ui/Picture';
import { Shelf } from '@/components/ui/Shelf';
import { PersonLink } from './links';

function initials(name: string): string {
  return name
    .split(' ')
    .map((w) => w[0])
    .join('')
    .slice(0, 3);
}

interface CastRowProps {
  title: string;
  cast: CastMember[] | null | undefined;
  crew?: CrewMember[] | null;
  /** Names to show beside the heading when there is no crew list (the library's creators). */
  creators?: string[] | null;
}

export function CastRow({ title, cast, crew, creators }: CastRowProps) {
  const [all, setAll] = useState(false);
  const list = cast ?? [];
  const makers = (crew ?? []).filter((c) => c.job === 'Creator' || c.job === 'Director');
  if (list.length === 0 && makers.length === 0) return null;
  const total = list.length + (crew?.length ?? 0);
  const note = (
    <>
      {makers.length > 0 ? (
        <span className="hidden md:inline">
          {makers[0].job === 'Creator' ? 'Created by ' : 'Directed by '}
          {makers.slice(0, 2).map((m, i) => (
            <span key={`${m.id}-${m.job}`}>
              {i > 0 && ', '}
              <PersonLink id={m.id} className="ti-person-link">
                {m.name}
              </PersonLink>
            </span>
          ))}
          {list.length > 12 && ' · '}
        </span>
      ) : (
        creators && creators.length > 0 && <span className="hidden md:inline">Created by {creators.join(', ')}{list.length > 12 && ' · '}</span>
      )}
      {total > 12 && (
        <button type="button" className="ti-seeall" onClick={() => setAll(true)}>
          See all {list.length}
        </button>
      )}
    </>
  );
  return (
    <Row title="Cast" note={note}>
      <Shelf size="small" list label="Cast" className="ti-cast">
        {list.slice(0, 20).map((c) => (
          <li key={`${c.id}-${c.character}`}>
            <PersonLink id={c.id} className="ti-cast-link">
              <Picture path={c.picture} size="w185" alt="" fallback={initials(c.name)} />
              <div className="ti-cast-name">{c.name}</div>
              {c.character && <div className="ti-cast-role">{c.character}</div>}
            </PersonLink>
          </li>
        ))}
      </Shelf>
      <Modal isOpen={all} onClose={() => setAll(false)} title={`Cast and crew of ${title}`} titleStyle="heading" size="md">
        <div className="ti-allcast">
          {(crew ?? []).length > 0 && (
            <section>
              <h3>Crew</h3>
              <ul>
                {(crew ?? []).map((c) => (
                  <li key={`${c.id}-${c.job}`}>
                    <PersonLink id={c.id} className="ti-allcast-row" onClick={() => setAll(false)}>
                      <Picture path={c.picture} size="w92" alt="" fallback={initials(c.name)} />
                      <span>
                        <span className="ti-allcast-name">{c.name}</span>
                        <span className="ti-allcast-role">{c.job}</span>
                      </span>
                    </PersonLink>
                  </li>
                ))}
              </ul>
            </section>
          )}
          <section>
            <h3>Cast</h3>
            <ul>
              {list.map((c) => (
                <li key={`${c.id}-${c.character}`}>
                  <PersonLink id={c.id} className="ti-allcast-row" onClick={() => setAll(false)}>
                    <Picture path={c.picture} size="w92" alt="" fallback={initials(c.name)} />
                    <span>
                      <span className="ti-allcast-name">{c.name}</span>
                      {c.character && <span className="ti-allcast-role">{c.character}</span>}
                    </span>
                  </PersonLink>
                </li>
              ))}
            </ul>
          </section>
        </div>
      </Modal>
    </Row>
  );
}
