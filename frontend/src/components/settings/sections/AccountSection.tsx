/**
 * @file AccountSection.tsx
 * @description Settings › Account, for everyone (Frameer's settings kit): your name and e-mail, the theme on this
 * device as three picture cards, and Sign-in: the password (a row that opens in place to the current and new password)
 * and Sign out. How Reel plays for you is on Settings › Playback.
 * Rules: the name is the person's own (PATCH /me), saved with the row's Save; the theme is this device's only
 * (stores/theme). A password change keeps the person signed in: the server answers a new token, which replaces the old
 * one. The current password is checked by signing in with it first, because the server answers a wrong one with 401,
 * which the session layer would take for an ended session and sign the person out. Under Yard the name, e-mail and
 * password are Yard's: locked rows lead to Yard's account page.
 * Used by: SettingsScreen.
 */
import { useId, useState, type FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ManagedByYard } from '@frameer/shell';
import { FIELD, Group, Row, SAVE_BUTTON, TextRow, ThemeCards } from '@frameer/settings';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import { setToken, signIn } from '@/api/session';
import { useAuth } from '@/stores/auth';
import { useSuiteInfo } from '@/stores/suite';
import { useTheme } from '@/stores/theme';
import { toast } from '@/stores/toast';
import { RowButton } from '../kit';
import { useSavingText } from '../store';
import { useUnsavedText } from '../unsaved';

function PasswordField({ label, value, onChange, autoComplete, hint }: { label: string; value: string; onChange: (v: string) => void; autoComplete: string; hint?: string }) {
  const id = useId();
  return (
    <div className="space-y-1">
      <label htmlFor={id} className="block text-[12.5px] font-medium text-[var(--ink-2)]">
        {label}
      </label>
      <input id={id} type="password" className={FIELD} value={value} onChange={(e) => onChange(e.target.value)} autoComplete={autoComplete} aria-describedby={hint ? `${id}-hint` : undefined} required />
      {hint ? (
        <p id={`${id}-hint`} className="text-[12px] text-[var(--ink-2)]">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

/** The password row: opens in place to the current password and the new one twice, with Change password. */
function PasswordRow({ email }: { email: string }) {
  const [open, setOpen] = useState(false);
  const [current, setCurrent] = useState('');
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useUnsavedText('account-password', open && (current !== '' || next !== '' || again !== ''));

  const clear = () => {
    setCurrent('');
    setNext('');
    setAgain('');
    setError('');
  };
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError('');
    if (next.length < 8) return setError('The new password must be at least 8 characters.');
    if (next !== again) return setError('The two new passwords are not the same.');
    setBusy(true);
    try {
      try {
        await signIn(email, current);
      } catch {
        throw new Error('The current password is not right.');
      }
      const out = await reel.changePassword(current, next);
      setToken(out.token);
      clear();
      setOpen(false);
      toast('Password changed. You stay signed in here.');
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Row
      line="lock"
      label="Password"
      value="Change"
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) clear();
      }}
    >
      <form onSubmit={(e) => void submit(e)} className="space-y-3" aria-label="Change password">
        {/* For password managers: which account this is. */}
        <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
        <PasswordField label="Current password" value={current} onChange={setCurrent} autoComplete="current-password" />
        <PasswordField label="New password" value={next} onChange={setNext} autoComplete="new-password" hint="At least 8 characters." />
        <PasswordField label="New password again" value={again} onChange={setAgain} autoComplete="new-password" />
        {error ? (
          <p role="alert" className="text-[12.5px] text-[var(--hue-red-ink)]">
            {error}
          </p>
        ) : null}
        <div className="flex justify-end">
          <button type="submit" className={SAVE_BUTTON} disabled={busy || !current || !next || !again}>
            {busy ? 'Changing…' : 'Change password'}
          </button>
        </div>
      </form>
    </Row>
  );
}

export function AccountSection() {
  const me = useAuth((s) => s.me);
  const logout = useAuth((s) => s.logout);
  const theme = useTheme();
  const savingText = useSavingText();
  const navigate = useNavigate();
  const suite = useSuiteInfo();
  if (!me) return null;
  const yard = `${suite.yardUrl}/account`;

  const saveName = (name: string) =>
    savingText(async () => {
      useAuth.setState({ me: await reel.updateMe({ name }) });
    });

  return (
    <div className="space-y-6">
      {suite.managed ? <ManagedByYard things="Your name, e-mail and password" verb="are" href={yard} linkLabel="Open your Yard account" /> : null}
      <Group title="You">
        {suite.managed ? (
          <>
            <Row line="rename" label="Name" hint="Change in Yard" value={me.person.name} href={yard} external testId="locked-row" />
            <Row line="mail" label="E-mail" hint="Change in Yard" value={me.person.email} href={yard} external testId="locked-row" />
          </>
        ) : (
          <>
            <TextRow line="rename" label="Name" value={me.person.name} placeholder="Your name" autoComplete="name" maxLength={80} useUnsaved={useUnsavedText} dirtyKey="account-name" onSave={saveName} />
            <Row line="mail" label="E-mail" hint="You sign in with it." value={me.person.email} />
          </>
        )}
      </Group>

      <ThemeCards value={theme.theme} onChange={theme.set} />

      <Group title="Sign-in" foot="Signing out here keeps your other devices signed in.">
        {suite.managed ? <Row line="lock" label="Password" hint="Change in Yard" value="Managed in Yard" href={yard} external testId="locked-row" /> : <PasswordRow email={me.person.email} />}
        <Row
          line="logout"
          label="Sign out on this device"
          control={
            <RowButton
              onClick={() => {
                logout();
                void navigate({ to: '/login' });
              }}
            >
              Sign out
            </RowButton>
          }
        />
      </Group>
    </div>
  );
}
