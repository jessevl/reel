/**
 * @file session.test.ts
 * @description signIn: the sign-in request carries no Authorization header even when a dead token is stored (PocketBase answers 401 to one before it looks at the password), and keeps the token it is given.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { getToken, setToken, signIn } from './session';

const jwt = (exp: number) => `x.${btoa(JSON.stringify({ exp }))}.y`;

describe('signIn', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    localStorage.clear();
    sessionStorage.clear();
  });

  it('goes without the stored token', async () => {
    setToken(jwt(1)); // long expired
    const seen: Headers[] = [];
    const fresh = jwt(4102444800);
    vi.stubGlobal('fetch', async (_url: string, init: RequestInit) => {
      seen.push(new Headers(init.headers));
      return new Response(JSON.stringify({ token: fresh }), { status: 200 });
    });
    expect(await signIn('a@b.c', 'pw')).toBe(fresh);
    expect(seen[0].get('Authorization')).toBeNull();
    expect(getToken()).toBe(fresh);
  });

  it('shows the reason of a 403, or says to sign in with Yard', async () => {
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ status: 403, message: 'Sign in with Yard.' }), { status: 403 }));
    await expect(signIn('a@b.c', 'pw')).rejects.toThrow('Sign in with Yard.');
    vi.stubGlobal('fetch', async () => new Response('', { status: 403 }));
    await expect(signIn('a@b.c', 'pw')).rejects.toThrow('Sign in with Yard.');
  });
});
