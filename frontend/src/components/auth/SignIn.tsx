/**
 * @file SignIn.tsx
 * @description The sign-in screen on Frameer's AuthShell, laid out like Drift's: the brand, the server chip, "Welcome back", e-mail and password, "Keep me signed in" (unchecked, the session ends with the tab), the button, who to ask about a forgotten password and the footnote; beside it on a wide screen the Reel mark tile with clay things floating around it (SignInArt). The server chip says whether Reel answered (ServerChip).
 * Used by: routes/login.
 */
import { useEffect, useState, type FormEvent } from 'react';
import { useRouter } from '@tanstack/react-router';
import { Button, Input } from '@frameer/components';
import { AuthShell, FormError } from '@frameer/shell';
import { AuthBrand, AuthEmailInput, AuthHint, KeepSignedIn } from '@frameer/shell/AuthParts';
import { ContinueWithYard } from '@frameer/shell';
import { startYardSignIn, takeReturn } from '@/lib/yardFlow';
import { useSuiteInfo } from '@/stores/suite';
import { KEYS } from '@/lib/storage-keys';
import { ServerChip } from './ServerChip';
import { SignInArt } from './SignInArt';
import { useAuth } from '@/stores/auth';

export function SignIn() {
  const router = useRouter();
  const { login, loading, error } = useAuth();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [keep, setKeep] = useState(true);
  const suite = useSuiteInfo();
  // On a public name (Yard's gate) the only way in is Yard: go there once per tab. A refusal or an error comes back to
  // this page and must not loop; the button stays for a retry.
  const autoYard = suite.managed && suite.public;
  useEffect(() => {
    if (!autoYard || sessionStorage.getItem(KEYS.yardAuto)) return;
    sessionStorage.setItem(KEYS.yardAuto, '1');
    startYardSignIn(suite.yardUrl, suite.clientId);
  }, [autoYard, suite.yardUrl, suite.clientId]);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (await login(email.trim(), password, keep)) router.history.replace(takeReturn());
  };
  const passwordForm = (
    <form className="space-y-4" aria-label="Sign in" onSubmit={submit}>
      <FormError message={error} />
      <AuthEmailInput value={email} onChange={setEmail} />
      <Input type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} required autoComplete="current-password" />
      <KeepSignedIn checked={keep} onChange={setKeep} />
      <Button type="submit" variant="primary" size="md" className="w-full" disabled={loading || !email.trim() || !password}>
        {loading ? 'Signing in…' : 'Sign in'}
      </Button>
      <AuthHint small>Forgot your password? Ask the person who runs this server to reset it.</AuthHint>
    </form>
  );
  return (
    <AuthShell brand={<AuthBrand app="reel" name="Reel" />} status={<ServerChip />} title="Welcome back" subtitle="Sign in to watch, find and follow your films and series on this server."
      footnote="Your films and series stay on this server." art={<SignInArt caption="Your films and series, at home" />}
    >
      {suite.managed ? (
        <div className="space-y-5" data-testid="managed-sign-in">
          <ContinueWithYard onClick={() => startYardSignIn(suite.yardUrl, suite.clientId)} />
        </div>
      ) : (
        passwordForm
      )}
    </AuthShell>
  );
}
