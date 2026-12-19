/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute } from '@tanstack/react-router';
import { Claim } from '@/components/auth/Claim';

function ClaimRoute() {
  const { token } = Route.useParams();
  return <Claim secret={token} />;
}

export const Route = createFileRoute('/claim/$token')({ component: ClaimRoute });
