/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createFileRoute, Navigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { rememberReturn } from '@/lib/yardFlow';
import { AppShell } from '@/components/shell/AppShell';
import { useAuth } from '@/stores/auth';

function Guard() {
  const { me, checked, check } = useAuth();
  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);
  if (!checked) return <div className="grid h-full place-items-center text-[var(--ink-3)]">Loading…</div>;
  if (!me) {
    // A deep link survives the sign-in: Continue with Yard and the password form bring the person back to it.
    rememberReturn(window.location.pathname + window.location.search);
    return <Navigate to="/login" replace />;
  }
  return <AppShell />;
}

export const Route = createFileRoute('/_app')({ component: Guard });
