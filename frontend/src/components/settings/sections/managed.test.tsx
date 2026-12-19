/**
 * @file managed.test.tsx
 * @description Settings under Yard: Account shows name, e-mail and password as locked rows (the owner too: nobody has a password under Yard), People is read-only with "Add person in Yard" and no add, reset or remove buttons; standalone keeps every control (the password row opens in place to its form).
 * Used by: vitest.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Me } from '@/api/types';
import { useAuth } from '@/stores/auth';
import { useSuite } from '@/stores/suite';
import { AccountSection } from './AccountSection';
import { PeopleSection } from './PeopleSection';

const people = [
  { id: 'u0', name: 'Jelle', email: 'jelle@example.com', admin: true, owner: true, last_login_at: '' },
  { id: 'u1', name: 'Sanne', email: 'sanne@example.com', admin: false, owner: false, last_login_at: '' },
];

function as(owner: boolean) {
  useAuth.setState({ me: { person: { id: owner ? 'u0' : 'u1', name: owner ? 'Jelle' : 'Sanne', email: owner ? 'jelle@example.com' : 'sanne@example.com', admin: owner, owner }, preferences: {} } as unknown as Me, checked: true });
}

function managed(on: boolean) {
  useSuite.setState({ info: on ? { managed: true, yardUrl: 'https://box.local', clientId: 'reel', public: false } : { managed: false, yardUrl: '', clientId: 'reel', public: false }, loaded: true });
}

beforeEach(() => {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(Response.json({ people }))));
});

describe('Settings › Account under Yard', () => {
  it('a member: name, e-mail and password are locked rows with Change in Yard', async () => {
    as(false);
    managed(true);
    render(<AccountSection />);
    expect(screen.getAllByTestId('locked-row')).toHaveLength(3);
    expect(screen.queryByRole('form', { name: 'Change password' })).toBeNull();
    expect(screen.getAllByRole('link', { name: /Change in Yard/ })[0].getAttribute('href')).toBe('https://box.local/account');
  });

  it('the owner has no password form either', () => {
    as(true);
    managed(true);
    render(<AccountSection />);
    expect(screen.getAllByTestId('locked-row')).toHaveLength(3);
    expect(screen.queryByRole('form', { name: 'Change password' })).toBeNull();
  });

  it('standalone: editable name and the password form, no strip', () => {
    as(true);
    managed(false);
    render(<AccountSection />);
    expect(screen.queryByTestId('managed-strip')).toBeNull();
    expect(screen.queryAllByTestId('locked-row')).toHaveLength(0);
    // The password row opens in place to its form.
    fireEvent.click(screen.getByRole('button', { name: /^Password/ }));
    expect(screen.getByRole('form', { name: 'Change password' })).toBeTruthy();
  });
});

describe('Settings › People under Yard', () => {
  it('is read-only and sends adding to Yard', async () => {
    as(true);
    managed(true);
    render(<PeopleSection />);
    await screen.findAllByText('Sanne');
    expect(screen.getByTestId('managed-strip').textContent).toContain('People are managed in Yard.');
    expect(screen.getByRole('link', { name: /Add person in Yard/ }).getAttribute('href')).toBe('https://box.local/people');
    expect(screen.queryByRole('button', { name: 'Add a person' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Make admin' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Remove' })).toBeNull();
  });

  it('standalone keeps adding and the per-person buttons', async () => {
    as(true);
    managed(false);
    render(<PeopleSection />);
    await screen.findAllByText('Sanne');
    expect(screen.getByRole('button', { name: 'Add a person' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Make admin' })).toBeTruthy();
  });
});
