/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
import { createRootRoute, Outlet } from '@tanstack/react-router';
import { ThemeInitializer } from '@frameer/components';
import { ToastHost } from '@/components/ui/ToastHost';
import { useTheme } from '@/stores/theme';

function Root() {
  const theme = useTheme((s) => s.theme);
  return (
    <>
      <ThemeInitializer theme={theme} />
      <Outlet />
      <ToastHost />
    </>
  );
}

export const Route = createRootRoute({ component: Root });
