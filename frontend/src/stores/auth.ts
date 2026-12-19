/**
 * @file auth.ts
 * @description Who is signed in: sign-in with e-mail and password (only the token is kept, api/session), the person
 * and their preferences from /v1/me, sign-out, and the claim link's token handover.
 * Signing in with Yard posts the id token and keeps the answer like a password sign-in.
 * Used by: routes/__root (the check at start), the sign-in and claim screens, Settings › Account.
 */
import { create } from 'zustand';
import { resetSuiteApps } from '@frameer/shell';
import { reel } from '@/api/reel';
import { clearToken, getToken, onSessionExpired, setToken, signIn } from '@/api/session';
import { postYardSignIn } from '@/api/suite';
import { messageOf } from '@/api/client';
import type { Me } from '@/api/types';

interface AuthState {
  me: Me | null;
  checked: boolean;
  loading: boolean;
  error: string | null;
  check: () => Promise<boolean>;
  login: (email: string, password: string, keep?: boolean) => Promise<boolean>;
  /** Signs in with the id token Yard issued: the same session as a password sign-in. Throws a sentence to show. */
  loginWithYard: (idToken: string, nonce: string) => Promise<void>;
  adopt: (token: string) => Promise<boolean>;
  logout: () => void;
  refreshMe: () => Promise<void>;
}

export const useAuth = create<AuthState>((set, get) => ({
  me: null,
  checked: false,
  loading: false,
  error: null,
  check: async () => {
    if (!getToken()) {
      set({ checked: true, me: null });
      return false;
    }
    try {
      const me = await reel.me();
      set({ me, checked: true });
      return true;
    } catch {
      set({ me: null, checked: true });
      return false;
    }
  },
  login: async (email, password, keep) => {
    set({ loading: true, error: null });
    try {
      await signIn(email, password, keep);
      const me = await reel.me();
      set({ me, loading: false, checked: true });
      return true;
    } catch (err) {
      clearToken();
      set({ loading: false, error: messageOf(err) });
      return false;
    }
  },
  loginWithYard: async (idToken, nonce) => {
    const token = await postYardSignIn(idToken, nonce);
    setToken(token, true);
    try {
      set({ me: await reel.me(), checked: true });
    } catch (err) {
      clearToken();
      throw new Error(messageOf(err), { cause: err });
    }
  },
  adopt: async (token) => {
    setToken(token);
    return get().check();
  },
  logout: () => {
    clearToken();
    resetSuiteApps();
    set({ me: null });
  },
  refreshMe: async () => {
    try {
      set({ me: await reel.me() });
    } catch {
      /* keep what we have */
    }
  },
}));

onSessionExpired(() => {
  resetSuiteApps();
  useAuth.setState({ me: null });
});

export const useIsAdmin = () => useAuth((s) => !!s.me?.person.admin);
