/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
/**
 * @file _app.title.$id.tsx
 * @description A library title by its id: moves on to the title's one address (/title/$kind/$tmdbId), keeping
 * `?subtitles=`; a folder without a TMDB number stays here.
 * Used by: the router.
 */
import { createFileRoute } from '@tanstack/react-router';
import { TitleById } from '@/components/title/TitleRoute';
import { validateTitleSearch } from '@/components/title/titleSearch';

function RouteComponent() {
  const params = Route.useParams();
  const search = Route.useSearch();
  return <TitleById id={params.id} search={search} />;
}

export const Route = createFileRoute('/_app/title/$id')({ validateSearch: validateTitleSearch, component: RouteComponent });
