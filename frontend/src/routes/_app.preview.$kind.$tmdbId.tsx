/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute, Navigate } from '@tanstack/react-router';

/** The old preview address: a title has one page now, at /title/{kind}/{tmdbId}. */
function RouteComponent() {
  const params = Route.useParams();
  return <Navigate to="/title/$kind/$tmdbId" params={{ kind: params.kind, tmdbId: params.tmdbId }} replace />;
}

export const Route = createFileRoute('/_app/preview/$kind/$tmdbId')({ component: RouteComponent });
