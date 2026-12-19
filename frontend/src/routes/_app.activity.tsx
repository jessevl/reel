/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
/**
 * @file _app.activity.tsx
 * @description Activity's route. `?tab=problems` (or blocklist, history, downloads) opens on that segment, so the rail,
 * Tonight and a toast can point at the problems.
 * Used by: the router.
 */
import { createFileRoute } from '@tanstack/react-router';
import { ActivityScreen } from '@/components/activity/ActivityScreen';

export interface ActivitySearch {
  tab?: string;
}

function validateSearch(search: Record<string, unknown>): ActivitySearch {
  return typeof search.tab === 'string' && search.tab ? { tab: search.tab } : {};
}

function RouteComponent() {
  const { tab } = Route.useSearch();
  return <ActivityScreen key={tab ?? ''} tab={tab} />;
}

export const Route = createFileRoute('/_app/activity')({ validateSearch, component: RouteComponent });
