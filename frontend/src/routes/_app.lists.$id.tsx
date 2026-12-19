/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute } from '@tanstack/react-router';
import { ListScreen } from '@/components/discover/ListScreen';

function RouteComponent() {
  const params = Route.useParams();
  return <ListScreen id={params.id} />;
}

export const Route = createFileRoute('/_app/lists/$id')({ component: RouteComponent });
