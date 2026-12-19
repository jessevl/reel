/**
 * @file SignIn.public.test.tsx
 * @description The sign-in screen on a public name (Yard's gate): Continue with Yard starts on its own, once per tab, and the button stays for a retry; on the home name nothing starts by itself.
 * Used by: vitest.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const start = vi.hoisted(() => vi.fn());
vi.mock('@/lib/yardFlow', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/lib/yardFlow')>()), startYardSignIn: start }));

import { useSuite } from '@/stores/suite';
import { SignIn } from './SignIn';

async function show() {
  const root = createRootRoute({ component: SignIn });
  const router = createRouter({ routeTree: root, history: createMemoryHistory({ initialEntries: ['/login'] }) });
  await act(() => router.load());
  const view = render(<RouterProvider router={router} />);
  await screen.findByRole('heading', { name: 'Welcome back' });
  return view;
}

beforeEach(() => {
  vi.clearAllMocks();
  sessionStorage.clear();
});

/** The server's /api/suite/info answer; the store fetches it once per page and keeps it. */
function serverSays(info: Record<string, unknown>) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(Response.json(info))));
}

describe('SignIn on a public name', () => {
  it('goes straight to Yard once per tab, and the button retries', async () => {
    serverSays({ managed: true, yardUrl: 'https://signin.example.net', clientId: 'reel', public: true });
    useSuite.setState({ info: { managed: true, yardUrl: 'https://signin.example.net', clientId: 'reel', public: true }, loaded: true });
    const first = await show();
    await waitFor(() => expect(start).toHaveBeenCalledTimes(1));
    expect(start).toHaveBeenCalledWith('https://signin.example.net', 'reel');
    first.unmount();
    await show(); // a refusal comes back here: no second automatic redirect
    await new Promise((r) => setTimeout(r, 20));
    expect(start).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Continue with Yard' }));
    expect(start).toHaveBeenCalledTimes(2);
  });

  it('does not redirect on the home name', async () => {
    serverSays({ managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false });
    useSuite.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false }, loaded: true });
    await show();
    await new Promise((r) => setTimeout(r, 20));
    expect(start).not.toHaveBeenCalled();
  });
});
