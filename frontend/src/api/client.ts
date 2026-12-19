/**
 * @file client.ts
 * @description The one way the app talks to Reel's /v1 API: JSON in and out, the sign-in token added, and errors as
 * ApiError carrying the server's sentence ({error_message}) and status, so screens can show it as is.
 * Used by: api/reel (the typed calls), stores.
 */
import { authedFetch } from './session';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await authedFetch(`/v1${path}`, {
      method,
      signal,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err;
    throw new ApiError(0, 'Reel cannot be reached. Check the connection.');
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown;
  try {
    data = text ? JSON.parse(text) : undefined;
  } catch {
    data = undefined;
  }
  if (!res.ok) {
    const msg = (data as { error_message?: string; message?: string } | undefined)?.error_message ?? (data as { message?: string } | undefined)?.message;
    throw new ApiError(res.status, msg || `The server answered ${res.status}.`);
  }
  return data as T;
}

export const http = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body ?? {}),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body ?? {}),
  patch: <T>(path: string, body?: unknown) => request<T>('PATCH', path, body ?? {}),
  del: <T>(path: string) => request<T>('DELETE', path),
};

/** A message to show for any error. */
export function messageOf(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return 'Something went wrong.';
}

/** A TMDB picture through Reel's cache. Sizes: w92 w154 w185 w300 w342 w500 w780 w1280 original. */
export function imageUrl(path: string | null | undefined, size = 'w342'): string {
  if (!path) return '';
  return `/images/${size}/${path.replace(/^\//, '')}`;
}
