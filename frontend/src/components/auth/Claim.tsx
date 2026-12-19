/**
 * @file Claim.tsx
 * @description The claim link Yard hands out: says who it is for, sets the first password and signs in (under Yard there is no password: one "Open Reel" button). Same brand and footnote as the sign-in screen.
 * Used by: routes/claim.$token.
 */
import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button, Input } from '@frameer/components';
import { AuthShell, FormError } from '@frameer/shell';
import { AuthBrand } from '@frameer/shell/AuthParts';
import { SignInArt } from './SignInArt';
import { acceptClaim, lookupClaim, type ClaimDetails } from '@frameer/auth';
import { useAuth } from '@/stores/auth';

export function Claim({ secret }: { secret: string }) {
  const navigate = useNavigate();
  const adopt = useAuth((s) => s.adopt);
  const [details, setDetails] = useState<ClaimDetails | null>(null);
  const [state, setState] = useState<'loading' | 'ok' | 'dead' | 'error'>('loading');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    void lookupClaim(secret).then((r) => {
      if (r.kind === 'ok') {
        setDetails(r.details);
        setState('ok');
      } else setState(r.kind);
    });
  }, [secret]);
  const managed = details?.managed === true;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const r = await acceptClaim(secret, managed ? undefined : password);
    setBusy(false);
    if (r.kind === 'ok') {
      await adopt(r.token);
      navigate({ to: '/', replace: true });
    } else if (r.kind === 'invalid') setError(r.message);
    else if (r.kind === 'dead') setState('dead');
    else setError('Reel could not set the password. Try again.');
  };
  const brand = <AuthBrand app="reel" name="Reel" />;
  if (state === 'dead') return <AuthShell brand={brand} title="This link no longer works" subtitle="It was used already or it expired. Ask Yard for a new one.">{null}</AuthShell>;
  if (state !== 'ok' || !details) return <AuthShell brand={brand} title="Opening your link…">{state === 'error' ? <p>Reel cannot be reached.</p> : null}</AuthShell>;
  return (
    <AuthShell
      brand={brand}
      title={`Welcome, ${details.person.name}`}
      subtitle={managed ? `${details.person.email} signs in with Yard from now on.` : `Choose a password for ${details.person.email}.`}
      footnote="Your films and series stay on this server."
      art={<SignInArt caption="Make yourself at home" />}
    >
      <form className="space-y-4" onSubmit={submit}>
        <FormError message={error} />
        {!managed && <Input type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={8} autoComplete="new-password" />}
        <Button type="submit" variant="primary" size="md" className="w-full" disabled={busy}>
          {busy ? (managed ? 'Opening…' : 'Setting it…') : managed ? 'Open Reel' : 'Set password and sign in'}
        </Button>
      </form>
    </AuthShell>
  );
}
