/**
 * @file YardCallback.tsx
 * @description `/suite/callback`: Frameer's `YardCallback` page (`@frameer/auth`) with Reel's flow, sign-in, brand and Yard details. It clears the fragment, checks `state`, posts the token and lands where the person started; a failed sign-in says why and offers another try, or goes back to /login when Reel is not managed.
 * Used by: routes/suite.callback.
 */
import { YardCallback as FrameerYardCallback } from '@frameer/auth';
import { AuthBrand } from '@frameer/shell/AuthParts';
import { yardFlow } from '@/lib/yardFlow';
import { useAuth } from '@/stores/auth';
import { useSuiteInfo } from '@/stores/suite';

const signIn = (idToken: string, nonce: string) => useAuth.getState().loginWithYard(idToken, nonce);

export function YardCallback() {
  const info = useSuiteInfo();
  return <FrameerYardCallback flow={yardFlow} signIn={signIn} yard={info} brand={<AuthBrand app="reel" name="Reel" />} backTo="/login" />;
}
