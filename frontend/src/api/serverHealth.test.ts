/**
 * @file serverHealth.test.ts
 * @description serverVersion: the version from a healthy answer, an empty one when it is missing, null when the server fails or cannot be reached.
 */
import { describe, expect, it } from 'vitest';
import { serverVersion } from './serverHealth';

const answer = (status: number, body: unknown) => (async () => new Response(JSON.stringify(body), { status })) as unknown as typeof fetch;

describe('serverVersion', () => {
  it('reads the version from a healthy answer', async () => {
    expect(await serverVersion(answer(200, { status: 'ok', version: '0.6.1' }))).toBe('0.6.1');
    expect(await serverVersion(answer(200, { status: 'ok' }))).toBe('');
  });

  it('is null when the server fails or is out of reach', async () => {
    expect(await serverVersion(answer(503, {}))).toBeNull();
    expect(await serverVersion((async () => { throw new Error('offline'); }) as unknown as typeof fetch)).toBeNull();
  });
});
