/**
 * @file YardCallback.test.tsx
 * @description /suite/callback: a returned token with the right state is posted with the saved nonce and the person lands where they started; a state that was not started here, or a link without a token, is refused in words and nothing is posted.
 * Used by: vitest.
 */
import { act, render, screen, waitFor } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { KEYS } from '@/lib/storage-keys';
import { useAuth } from '@/stores/auth';
import { useSuite } from '@/stores/suite';
import { YardCallback } from './YardCallback';

function fetchMock(posts: string[]) {
  return vi.fn((url: string, init?: RequestInit) => {
    if (url === '/api/suite/signin') {
      posts.push(String(init?.body));
      return Promise.resolve(Response.json({ token: 'session-token' }));
    }
    if (url === '/v1/me') return Promise.resolve(Response.json({ person: { id: 'u1', name: 'Sanne', email: 's@example.com', admin: false, owner: false }, preferences: {} }));
    return Promise.resolve(new Response('{}', { status: 200 }));
  });
}

async function arrive(hash: string) {
  window.history.replaceState(null, '', `/suite/callback${hash}`);
  const root = createRootRoute();
  const callback = createRoute({ getParentRoute: () => root, path: '/suite/callback', component: YardCallback });
  const title = createRoute({ getParentRoute: () => root, path: '/title/$id', component: () => <p>The title page</p> });
  const router = createRouter({ routeTree: root.addChildren([callback, title]), history: createMemoryHistory({ initialEntries: ['/suite/callback'] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
  useAuth.setState({ me: null, checked: false });
  useSuite.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false }, loaded: true });
});

describe('YardCallback', () => {
  it('posts the token with the saved nonce, clears the fragment and lands where the person started', async () => {
    const posts: string[] = [];
    vi.stubGlobal('fetch', fetchMock(posts));
    sessionStorage.setItem(KEYS.yardSignIn, JSON.stringify({ state: 's1', nonce: 'n1', returnTo: '/title/42' }));
    const router = await arrive('#id_token=tok&state=s1');
    await screen.findByText('The title page');
    expect(JSON.parse(posts[0])).toEqual({ idToken: 'tok', nonce: 'n1' });
    expect(window.location.hash).toBe('');
    expect(router.state.location.pathname).toBe('/title/42');
    expect(localStorage.getItem(KEYS.authToken)).toBe('session-token');
  });

  it.each(['//evil.example/x', 'https://evil.example', '/\\evil.example'])('lands on the root, not %s, when the saved start is tampered with', async (bad) => {
    vi.stubGlobal('fetch', fetchMock([]));
    sessionStorage.setItem(KEYS.yardSignIn, JSON.stringify({ state: 's1', nonce: 'n1', returnTo: bad }));
    const router = await arrive('#id_token=tok&state=s1');
    await waitFor(() => expect(localStorage.getItem(KEYS.authToken)).toBe('session-token'));
    expect(router.state.location.pathname).toBe('/');
  });

  it('refuses a state that was not started here and posts nothing', async () => {
    const posts: string[] = [];
    vi.stubGlobal('fetch', fetchMock(posts));
    sessionStorage.setItem(KEYS.yardSignIn, JSON.stringify({ state: 'other', nonce: 'n1', returnTo: '/' }));
    await arrive('#id_token=tok&state=s1');
    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('was not started here'));
    expect(posts).toHaveLength(0);
    expect(screen.getByRole('button', { name: 'Try again with Yard' })).toBeTruthy();
  });

  it('says so when the link has no token', async () => {
    vi.stubGlobal('fetch', fetchMock([]));
    await arrive('#state=s1');
    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('no token'));
  });
});
