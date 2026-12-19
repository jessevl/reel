/**
 * @file SignIn.managed.test.tsx
 * @description The sign-in screen under Yard: Continue with Yard is the primary button, nothing else (no password form, even for the owner); standalone shows the form alone.
 * Used by: vitest.
 */
import { act, render, screen } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useSuite } from '@/stores/suite';
import { SignIn } from './SignIn';

async function show() {
  const root = createRootRoute({ component: SignIn });
  const router = createRouter({ routeTree: root, history: createMemoryHistory({ initialEntries: ['/login'] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  await screen.findByRole('heading', { name: 'Welcome back' });
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{}', { status: 200 }))));
});

describe('SignIn', () => {
  it('standalone: the password form, no Yard button', async () => {
    useSuite.setState({ info: { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
    await show();
    expect(screen.getByRole('form', { name: 'Sign in' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Continue with Yard/ })).toBeNull();
  });

  it('managed: only Continue with Yard, no password form and no owner link', async () => {
    useSuite.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false }, loaded: true });
    await show();
    expect(screen.getByRole('button', { name: 'Continue with Yard' })).toBeTruthy();
    expect(screen.queryByRole('form', { name: 'Sign in' })).toBeNull();
    expect(screen.queryByRole('button', { name: /owner sign-in/i })).toBeNull();
    expect(screen.queryByLabelText(/^password$/i)).toBeNull();
    expect(screen.getAllByRole('button').filter((b) => b.textContent?.includes('Yard'))).toHaveLength(1);
  });
});
