/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute } from '@tanstack/react-router';
import { PersonScreen } from '@/components/person/PersonScreen';

function RouteComponent() {
  const params = Route.useParams();
  return <PersonScreen id={params.id} />;
}

export const Route = createFileRoute('/_app/person/$id')({ component: RouteComponent });
