/**
 * @file titleSearch.ts
 * @description The query a title page takes: `?subtitles=<fileId>[&lang=nl]` opens the subtitle chooser for that file
 * (a contract: Activity › Subtitles and subtitle problems link to it). Both title routes validate it the same way, and
 * the redirect from a library id to the title's one address keeps it.
 * Used by: routes/_app.title.$id, routes/_app.title.$kind.$tmdbId, TitleRoute.
 */
export interface TitleSearch {
  subtitles?: string;
  lang?: string;
}

export function validateTitleSearch(search: Record<string, unknown>): TitleSearch {
  const out: TitleSearch = {};
  // The router parses values as JSON, so an id made of digits arrives as a number.
  if ((typeof search.subtitles === 'string' && search.subtitles) || typeof search.subtitles === 'number') out.subtitles = String(search.subtitles);
  if (typeof search.lang === 'string' && /^[a-z]{2,3}(-[a-z]{2})?$/i.test(search.lang)) out.lang = search.lang.toLowerCase();
  return out;
}
