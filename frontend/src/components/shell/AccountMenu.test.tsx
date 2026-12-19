/**
 * @file AccountMenu.test.tsx
 * @description The rail's account menu: the person's avatar opens a menu with name and e-mail, Your account and Sign out; managed by Yard it also says "Signed in with Yard" and links to the Yard account; standalone it shows neither.
 * Used by: vitest.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { beforeEach, describe, expect, it } from 'vitest';
import type { Me } from '@/api/types';
import { useAuth } from '@/stores/auth';
import { useSuite } from '@/stores/suite';
import { AccountMenu } from './AccountMenu';

async function open() {
  const root = createRootRoute({ component: AccountMenu });
  const router = createRouter({ routeTree: root, history: createMemoryHistory({ initialEntries: ['/'] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  fireEvent.click(await screen.findByRole('button', { name: 'Account (Sanne)' }));
}

beforeEach(() => {
  useAuth.setState({ me: { person: { id: 'u1', name: 'Sanne', email: 'sanne@example.com', admin: false, owner: false }, preferences: {} } as unknown as Me, checked: true });
  useSuite.setState({ info: { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
});

describe('AccountMenu', () => {
  it('standalone: name, e-mail, Your account and Sign out, no Yard words', async () => {
    await open();
    expect(screen.getByText('sanne@example.com')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Your account/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Sign out/ })).toBeTruthy();
    expect(screen.queryByText(/Signed in with Yard/)).toBeNull();
    expect(screen.queryByRole('link', { name: /Yard account/ })).toBeNull();
  });

  it('managed: says so and links to the Yard account', async () => {
    useSuite.setState({ info: { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false }, loaded: true });
    await open();
    expect(screen.getByText('Signed in with Yard')).toBeTruthy();
    expect(screen.getByRole('link', { name: /Yard account/ }).getAttribute('href')).toBe('https://box.local/account');
  });
});
