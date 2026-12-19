/**
 * @file TitleRoute.tsx
 * @description One page per title at one address, /title/{series|film}/{tmdbId}, whether the title is in the library
 * or not. The library's page (by TMDB number, from Reel's own database) and TMDB's details load side by side: in the
 * library it is the full title page (seasons, files, downloads, the release panel, follow and profile), filled in with
 * TMDB's videos and whole cast when they arrive; outside it, TMDB's page with the add card. Adding switches to the
 * library page in place. /title/{id} (a library id) moves on to the TMDB address, except for a folder Reel could not
 * match yet, which has no TMDB number and stays at its id.
 * Used by: routes/_app.title.$kind.$tmdbId, routes/_app.title.$id.
 */
import { useEffect } from 'react';
import { Link, Navigate } from '@tanstack/react-router';
import { Button } from '@frameer/components';
import { reel } from '@/api/reel';
import { ApiError, messageOf } from '@/api/client';
import type { Kind, TitleDetails, TitlePage } from '@/api/types';
import { Page } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { resetPatches, useItemView } from '@/components/discover/itemStore';
import { isKind } from '@/components/discover/kit';
import { ErrorState } from '@/components/discover/parts';
import { useLoad } from '@/components/discover/useLoad';
import { OutsideTitle } from './OutsideTitle';
import { TitleScreen } from './TitleScreen';
import type { TitleSearch } from './titleSearch';

export function TitleRoute({ kind, tmdbId, search = {} }: { kind: string; tmdbId: string; search?: TitleSearch }) {
  const id = Number(tmdbId);
  if (!isKind(kind) || !Number.isInteger(id) || id <= 0) {
    return (
      <Page title="Not found">
        <Empty picture="nothing-found" icon="search" title="Not found">
          This address does not point at a series or film.
        </Empty>
      </Page>
    );
  }
  return <ByTmdb key={`${kind}:${id}`} kind={kind} id={id} search={search} />;
}

/** The library page, or null when the title is not in the library. */
async function lookup(kind: Kind, id: number): Promise<TitlePage | null> {
  try {
    return await reel.titleByTmdb(kind, id);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) return null;
    throw err;
  }
}

function ByTmdb({ kind, id, search }: { kind: Kind; id: number; search: TitleSearch }) {
  const library = useLoad(`library:${kind}:${id}`, () => lookup(kind, id));
  const details = useLoad(`details:${kind}:${id}`, async (signal) => {
    const d = await reel.titleDetails(kind, id, signal);
    resetPatches();
    return d;
  });
  const word = kind === 'film' ? 'Film' : 'Series';

  if (library.data) return <TitleScreen id={library.data.title.id} initial={library.data} details={details.data ?? null} subtitles={search.subtitles} lang={search.lang} />;
  if (library.loading && library.data === undefined)
    return (
      <Page title={word}>
        <Loading />
      </Page>
    );
  if (library.error)
    return (
      <Page title={word}>
        <ErrorState error={library.error} onRetry={library.reload} />
      </Page>
    );
  // Not in the library: TMDB's page.
  if (details.data) return <Outside d={details.data} onAdded={library.reload} />;
  if (details.loading)
    return (
      <Page title={word}>
        <Loading />
      </Page>
    );
  return (
    <Page title={word}>
      <ErrorState error={details.error} onRetry={details.reload} />
    </Page>
  );
}

/** TMDB's page; once the title is added (the item's patch says so), the library page takes over. */
function Outside({ d, onAdded }: { d: TitleDetails; onAdded: () => void }) {
  const view = useItemView(d);
  const added = !!view.library;
  useEffect(() => {
    if (added) onAdded();
  }, [added, onAdded]);
  return <OutsideTitle d={d} />;
}

/** /title/{id}: a library id. Moves on to the TMDB address; a folder without a TMDB number keeps this one. */
export function TitleById({ id, search = {} }: { id: string; search?: TitleSearch }) {
  const page = useLoad(`title:${id}`, () => reel.title(id));
  if (page.data && page.data.title.tmdb_id > 0)
    return <Navigate to="/title/$kind/$tmdbId" params={{ kind: page.data.title.kind, tmdbId: String(page.data.title.tmdb_id) }} search={search} replace />;
  if (page.data) return <TitleScreen id={id} initial={page.data} subtitles={search.subtitles} lang={search.lang} />;
  if (page.error) {
    const missing = page.error instanceof ApiError && page.error.status === 404;
    return (
      <Page title={missing ? 'Not found' : 'Title'}>
        {missing ? (
          <Empty picture="nothing-found" icon="search" title="Not in the library" action={<Link to="/discover">Find it in Discover</Link>}>
            This title was removed, or the link is old.
          </Empty>
        ) : (
          <Empty picture="error" icon="warning" title="This page did not load" action={<Button size="sm" variant="secondary" onClick={page.reload}>Try again</Button>}>
            {messageOf(page.error)}
          </Empty>
        )}
      </Page>
    );
  }
  return (
    <Page title="Title">
      <Loading />
    </Page>
  );
}
