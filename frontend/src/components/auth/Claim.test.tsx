/**
 * @file Claim.test.tsx
 * @description The claim page under Yard: no password field, one "Open Reel" button that accepts without a password; standalone keeps the password field.
 * Used by: vitest.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { Claim } from './Claim';

const api = vi.hoisted(() => ({ lookupClaim: vi.fn(), acceptClaim: vi.fn() }));
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn() }));
vi.mock('@frameer/auth', () => api);
vi.mock('@/stores/auth', () => ({ useAuth: (select: (s: { adopt: () => Promise<void> }) => unknown) => select({ adopt: async () => {} }) }));

const person = { name: 'Sam', email: 'sam@home.lan' };
const household = { name: 'Home', timeZone: 'Europe/Amsterdam' };

beforeEach(() => vi.clearAllMocks());

describe('Claim', () => {
  it('under Yard has no password field and accepts without one', async () => {
    api.lookupClaim.mockResolvedValue({ kind: 'ok', details: { person, household, managed: true } });
    api.acceptClaim.mockResolvedValue({ kind: 'error' });
    render(<Claim secret="abc" />);
    const button = await screen.findByRole('button', { name: 'Open Reel' });
    expect(screen.getByRole('heading', { name: 'Welcome, Sam' })).toBeTruthy();
    expect(screen.queryByLabelText('Password')).toBeNull();
    fireEvent.click(button);
    await waitFor(() => expect(api.acceptClaim).toHaveBeenCalledWith('abc', undefined));
  });

  it('standalone still asks for a password', async () => {
    api.lookupClaim.mockResolvedValue({ kind: 'ok', details: { person, household, managed: false } });
    render(<Claim secret="abc" />);
    expect(await screen.findByLabelText('Password')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Set password and sign in' })).toBeTruthy();
  });
});
