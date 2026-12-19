/**
 * @file SignIn.return.test.tsx
 * @description A signed-out deep link survives sign-in: the guard remembers the page when it sends the visit to /login, Continue with Yard carries it to /suite/callback, and the password form returns to it. Anything that is not a same-origin path is dropped.
 * Used by: vitest.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { routeTree } from '@/routeTree.gen';
import { KEYS } from '@/lib/storage-keys';
import { useAuth } from '@/stores/auth';
import { useSuite } from '@/stores/suite';

async function visit(path: string) {
  window.history.replaceState(null, '', path);
  const router = createRouter({ routeTree, history: createMemoryHistory({ initialEntries: [path] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
  useAuth.setState({ me: null, checked: true });
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      if (url.endsWith('/auth-with-password')) return Promise.resolve(Response.json({ token: 't' }));
      if (url === '/v1/me') return Promise.resolve(Response.json({ person: { id: 'u1', name: 'Sanne', email: 's@example.com', admin: false, owner: false }, preferences: {} }));
      return Promise.resolve(Response.json({}));
    }),
  );
});

describe('return to the starting page', () => {
  it('the guard remembers the deep link on the way to /login', async () => {
    useSuite.setState({ info: { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
    const router = await visit('/title/42?x=1');
    await screen.findByRole('heading', { name: 'Welcome back' });
    expect(router.state.location.pathname).toBe('/login');
    expect(sessionStorage.getItem(KEYS.signInReturn)).toBe('/title/42?x=1');
  });

  it('Continue with Yard carries it to /suite/callback', async () => {
    useSuite.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false }, loaded: true });
    await visit('/title/42');
    const assign = vi.fn();
    vi.spyOn(window, 'location', 'get').mockReturnValue({ ...window.location, assign, origin: 'https://reel.box.local' } as Location);
    fireEvent.click(await screen.findByRole('button', { name: 'Continue with Yard' }));
    const state = new URL(String(assign.mock.calls[0]?.[0])).searchParams.get('state') ?? '';
    expect(JSON.parse(sessionStorage.getItem(KEYS.yardSignIn) ?? '{}')).toMatchObject({ state, returnTo: '/title/42' });
    vi.restoreAllMocks();
  });

  it('the password form returns to it, once', async () => {
    useSuite.setState({ info: { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
    const router = await visit('/title/42');
    fireEvent.change(await screen.findByLabelText(/e-?mail/i), { target: { value: 's@example.com' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'secret-pass' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/title/42'));
    expect(sessionStorage.getItem(KEYS.signInReturn)).toBeNull();
  });

  it.each(['//evil.example/x', '/\\evil.example'])('does not remember %s as a place to return to', async (bad) => {
    useSuite.setState({ info: { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
    sessionStorage.setItem(KEYS.signInReturn, bad);
    const router = await visit('/login');
    fireEvent.change(await screen.findByLabelText(/e-?mail/i), { target: { value: 's@example.com' } });
    fireEvent.change(screen.getByLabelText('Password'), { target: { value: 'secret-pass' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/'));
    expect(window.location.hostname).not.toBe('evil.example');
  });
});
