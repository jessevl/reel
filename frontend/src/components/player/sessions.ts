/**
 * @file sessions.ts
 * @description Remux sessions the page holds. The server reuses a live session for the same file, audio track and
 * 10 s start bucket, so two plans (a re-plan, React's double mount in development, a Chromecast plan at the same spot)
 * can share one session id. Rules: a session is closed only when nothing holds it any more, a few seconds after its
 * last release (a re-plan that lands on the same session picks it up again in time); `closeNow` is for pagehide, when
 * a timer would never fire. A session nobody closes ends by itself on the server after 3 idle minutes.
 * Used by: controller.ts.
 */
import { reel } from '@/api/reel';

const holds = new Map<string, number>();
const CLOSE_DELAY = 4000;

export function hold(id: string | null | undefined): void {
  if (!id) return;
  holds.set(id, (holds.get(id) ?? 0) + 1);
}

export function release(id: string | null | undefined, delay = CLOSE_DELAY): void {
  if (!id) return;
  const left = (holds.get(id) ?? 0) - 1;
  if (left > 0) {
    holds.set(id, left);
    return;
  }
  holds.delete(id);
  window.setTimeout(() => {
    if (!holds.has(id)) void reel.closeSession(id).catch(() => undefined);
  }, delay);
}

/** Releases and, when nothing else holds it, closes at once (the page is going away). */
export function closeNow(id: string | null | undefined): void {
  if (!id) return;
  const left = (holds.get(id) ?? 0) - 1;
  if (left > 0) {
    holds.set(id, left);
    return;
  }
  holds.delete(id);
  void reel.closeSession(id).catch(() => undefined);
}
