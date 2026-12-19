/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
/**
 * @file _app.title.$kind.$tmdbId.tsx
 * @description A title's one page, in the library or not; `?subtitles=<fileId>[&lang=nl]` opens the subtitle chooser.
 * Used by: the router.
 */
import { createFileRoute } from '@tanstack/react-router';
import { TitleRoute } from '@/components/title/TitleRoute';
import { validateTitleSearch } from '@/components/title/titleSearch';

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return <TitleRoute kind={params.kind} tmdbId={params.tmdbId} search={search} />;
}

export const Route = createFileRoute('/_app/title/$kind/$tmdbId')({ validateSearch: validateTitleSearch, component: RouteComponent });
