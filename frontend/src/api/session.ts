/**
 * @file session.ts
 * @description The sign-in session: the PocketBase token, kept in localStorage (never the password) or, when "Keep me signed in"
 * is off, in sessionStorage so it ends with the tab, renewed when it gets old, and dropped when the server refuses it. `authedFetch` is the one way the app sends a request with it.
 * Used by: api/client, stores/auth.
 */
import { KEYS } from '@/lib/storage-keys';

const COLLECTION = '/api/collections/users';
const REFRESH_WINDOW_MS = 24 * 60 * 60 * 1000;

let token: string | null = null;
let loaded = false;
let inflight: Promise<boolean> | null = null;
const listeners = new Set<() => void>();

function load() {
  if (loaded) return;
  loaded = true;
  try {
    token = sessionStorage.getItem(KEYS.authToken) ?? localStorage.getItem(KEYS.authToken);
  } catch {
    token = null;
  }
}

export function getToken(): string | null {
  load();
  return token;
}

/** Stores the token. `keep` true: it outlives the browser (localStorage); false: it ends with the tab (sessionStorage); left out: it stays where it already is, as a renewal should. */
export function setToken(next: string, keep?: boolean) {
  loaded = true;
  token = next;
  try {
    const session = keep === undefined ? sessionStorage.getItem(KEYS.authToken) !== null : !keep;
    (session ? sessionStorage : localStorage).setItem(KEYS.authToken, next);
    (session ? localStorage : sessionStorage).removeItem(KEYS.authToken);
  } catch {
    /* private mode */
  }
}

export function clearToken() {
  loaded = true;
  token = null;
  try {
    localStorage.removeItem(KEYS.authToken);
    sessionStorage.removeItem(KEYS.authToken);
  } catch {
    /* nothing stored */
  }
}

/** Called when the server ends the session. Returns the unsubscribe. */
export function onSessionExpired(fn: () => void): () => void {
  listeners.add(fn);
  return () => void listeners.delete(fn);
}

function expiresAt(t: string): number {
  try {
    const payload = JSON.parse(atob(t.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')));
    return typeof payload.exp === 'number' ? payload.exp * 1000 : 0;
  } catch {
    return 0;
  }
}

/** Signs in with e-mail and password; returns the token. Throws an Error with a sentence to show. */
export async function signIn(email: string, password: string, keep?: boolean): Promise<string> {
  const res = await fetch(`${COLLECTION}/auth-with-password`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ identity: email, password }),
  });
  if (res.status === 429) throw new Error('Too many attempts. Wait a minute and try again.');
  if (res.status === 403) {
    // Under Yard the server says why (everyone must use Yard).
    const reason = ((await res.json().catch(() => null)) as { message?: string } | null)?.message;
    throw new Error(reason || 'Sign in with Yard.');
  }
  if (!res.ok) throw new Error('That e-mail and password do not match.');
  const body = (await res.json()) as { token?: string };
  if (!body.token) throw new Error('The server did not answer as expected.');
  setToken(body.token, keep);
  return body.token;
}

async function refresh(): Promise<boolean> {
  const current = getToken();
  if (!current) return false;
  if (!inflight) {
    inflight = (async () => {
      try {
        const res = await fetch(`${COLLECTION}/auth-refresh`, { method: 'POST', headers: { Authorization: `Bearer ${current}` } });
        if (res.status === 401 || res.status === 403 || res.status === 404) {
          clearToken();
          listeners.forEach((l) => l());
          return false;
        }
        if (!res.ok) return true; // keep the token; the server may be restarting
        const body = (await res.json()) as { token?: string };
        if (body.token) setToken(body.token);
        return true;
      } catch {
        return true; // offline: keep it
      } finally {
        inflight = null;
      }
    })();
  }
  return inflight;
}

/** fetch with the token; renews an old token first and retries once after a 401. */
export async function authedFetch(input: string, init: RequestInit = {}): Promise<Response> {
  const t = getToken();
  if (t && expiresAt(t) - Date.now() < REFRESH_WINDOW_MS) await refresh();
  const send = () => {
    const headers = new Headers(init.headers);
    const now = getToken();
    if (now) headers.set('Authorization', `Bearer ${now}`);
    return fetch(input, { ...init, headers });
  };
  let res = await send();
  if (res.status === 401 && getToken()) {
    if (await refresh()) res = await send();
    if (res.status === 401) {
      clearToken();
      listeners.forEach((l) => l());
    }
  }
  return res;
}
