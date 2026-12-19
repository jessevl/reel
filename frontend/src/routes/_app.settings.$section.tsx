/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute } from '@tanstack/react-router';
import { SettingsScreen } from '@/components/settings/SettingsScreen';

/** `?tab=schedules` opens Logs and schedules on its Schedules tab (Health's link to the jobs). */
export interface SettingsSearch {
  tab?: 'schedules';
  /** `?path=` opens Import files on a folder and reads it (Activity's "Match by hand"). */
  path?: string;
}

function validateSearch(search: Record<string, unknown>): SettingsSearch {
  const out: SettingsSearch = {};
  if (search.tab === 'schedules') out.tab = 'schedules';
  if (typeof search.path === 'string' && search.path) out.path = search.path;
  return out;
}

function RouteComponent() {
  const params = Route.useParams();
  return <SettingsScreen section={params.section} />;
}

export const Route = createFileRoute('/_app/settings/$section')({ validateSearch, component: RouteComponent });
