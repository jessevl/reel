/**
 * @file serverHealth.ts
 * @description The one public call the sign-in screen makes before anybody is signed in: Reel's own `/health` (backend internal/server/health.go), for the server chip's state and version. A plain fetch on the page's own origin, like claim.ts.
 * Used by: components/auth/ServerChip.
 */

/** The version when Reel answered, or null when it did not. */
export async function serverVersion(fetchImpl: typeof fetch = fetch): Promise<string | null> {
  try {
    const res = await fetchImpl('/health', { cache: 'no-store' });
    if (!res.ok) return null;
    const body = (await res.json()) as { version?: unknown };
    return typeof body.version === 'string' ? body.version : '';
  } catch {
    return null;
  }
}
