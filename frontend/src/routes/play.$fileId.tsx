/* eslint-disable react-refresh/only-export-components -- a route module exports Route next to its component */
/**
 * @file play.$fileId.tsx
 * @description The player's route, outside the signed-in shell (PlayerScreen checks the sign-in itself). Rules: the
 * screen is keyed by file, episode and start, so moving to the next episode starts a fresh player.
 * Used by: the router (links from title pages, Tonight, Up next).
 */
import { createFileRoute } from '@tanstack/react-router';
import { PlayerScreen } from '@/components/player/PlayerScreen';

/**
 * `?episode=<id>` names the episode (a file can hold two); `?t=<seconds>` starts there without asking to resume.
 * `?timing=1` opens Subtitle timing once playing (a contract: subtitle problems link to it); `?sub_site&sub_id&sub_lang`
 * plays with a subtitle from the chooser (Preview).
 */
export interface PlaySearch {
  episode?: string;
  t?: number;
  timing?: number;
  sub_site?: string;
  sub_id?: string;
  sub_lang?: string;
}

function validateSearch(search: Record<string, unknown>): PlaySearch {
  const out: PlaySearch = {};
  // The router parses values as JSON, so an id made of digits arrives as a number.
  if ((typeof search.episode === 'string' && search.episode) || typeof search.episode === 'number') out.episode = String(search.episode);
  const t = typeof search.t === 'number' ? search.t : typeof search.t === 'string' ? Number(search.t) : Number.NaN;
  if (Number.isFinite(t) && t >= 0) out.t = t;
  if (search.timing === 1 || search.timing === '1' || search.timing === true) out.timing = 1;
  for (const k of ['sub_site', 'sub_id', 'sub_lang'] as const) {
    const v = search[k];
    if ((typeof v === 'string' && v) || typeof v === 'number') out[k] = String(v);
  }
  return out;
}

function RouteComponent() {
  const { fileId } = Route.useParams();
  const { episode, t, timing, sub_site, sub_id, sub_lang } = Route.useSearch();
  const preview = sub_site && sub_id && sub_lang ? { site: sub_site, id: sub_id, lang: sub_lang } : undefined;
  return (
    <PlayerScreen
      key={`${fileId}:${episode ?? ''}:${t ?? ''}:${sub_site ?? ''}:${sub_id ?? ''}`}
      fileId={fileId}
      episodeId={episode}
      start={t}
      timing={timing === 1}
      preview={preview}
    />
  );
}

export const Route = createFileRoute('/play/$fileId')({ validateSearch, component: RouteComponent });
