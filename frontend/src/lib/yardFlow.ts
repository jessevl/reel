/**
 * @file yardFlow.ts
 * @description Reel's "Continue with Yard" flow: Frameer's `createYardSignIn` (`@frameer/auth`) bound to Reel's sessionStorage keys, with the page a signed-out visit started from remembered (`returnKey`) and the sign-in and claim screens never a place to return to.
 * Used by: SignIn (start, return), YardCallback (the flow) and the signed-in guard in routes/_app (remember).
 */
import { createYardSignIn } from '@frameer/auth';
import { KEYS } from './storage-keys';

export const yardFlow = createYardSignIn({ key: KEYS.yardSignIn, returnKey: KEYS.signInReturn, refusePaths: ['/login', '/claim/'] });

export const { startYardSignIn, takeReturn, rememberReturn } = yardFlow;
