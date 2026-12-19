/**
 * @file suite.ts
 * @description The two public suite calls the signed-out screens make: whether Yard manages this Reel (`GET /api/suite/info`) and signing in with the id token Yard issued (`POST /api/suite/signin`, answering the same PocketBase session as a password sign-in). Plain fetches on the page's own origin, because nobody is signed in yet.
 * Used by: stores/suite, stores/auth (loginWithYard).
 */

export interface SuiteInfo {
  managed: boolean;
  yardUrl: string;
  clientId: string;
  /** True when the browser reached Reel on a public name; `yardUrl` is then Yard's public sign-in address. */
  public: boolean;
}

export const STANDALONE: SuiteInfo = { managed: false, yardUrl: '', clientId: 'reel', public: false };

export async function fetchSuiteInfo(fetchImpl: typeof fetch = fetch): Promise<SuiteInfo> {
  const res = await fetchImpl('/api/suite/info', { cache: 'no-store' });
  if (!res.ok) return STANDALONE;
  const data = (await res.json()) as Record<string, unknown>;
  const yardUrl = typeof data.yardUrl === 'string' ? data.yardUrl : '';
  if (data.managed !== true || !yardUrl) return STANDALONE;
  return { managed: true, yardUrl, clientId: typeof data.clientId === 'string' ? data.clientId : 'reel', public: data.public === true };
}

/** Posts Yard's id token; resolves the session token or throws a sentence to show. */
export async function postYardSignIn(idToken: string, nonce: string, fetchImpl: typeof fetch = fetch): Promise<string> {
  const res = await fetchImpl('/api/suite/signin', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ idToken, nonce }),
  });
  if (res.status === 429) throw new Error('Too many attempts. Wait a minute and try again.');
  if (res.status === 403) throw new Error("You don't have access to Reel. Ask your Yard admin.");
  if (!res.ok) throw new Error('This sign-in link is not valid. Try again.');
  const body = (await res.json()) as { token?: unknown };
  if (typeof body.token !== 'string' || !body.token) throw new Error('The server did not sign you in.');
  return body.token;
}
