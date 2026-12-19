/**
 * @file PeopleSection.tsx
 * @description Settings › People (admins, Frameer's settings kit): how many people, admins and who signed in this week as
 * statistics, then everyone who can sign in, with Add a person, Make admin / Not an admin, Reset password and Remove
 * (asked first).
 * Rules: the owner (who set Reel up in Yard) cannot be removed, stays an admin and has their password reset in Yard,
 * so those buttons are not offered for them; nobody removes their own account here. Everyone can add titles; admin
 * only gates Settings. The server's sentence is shown when it refuses.
 * Used by: SettingsScreen.
 */
import { useState, type FormEvent } from 'react';
import { ManagedByYard } from '@frameer/shell';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Person } from '@/api/types';
import { ago, stamp } from '@/lib/format';
import { useAuth } from '@/stores/auth';
import { useSuiteInfo } from '@/stores/suite';
import { toast } from '@/stores/toast';
import { Group, Note, ROW_BUTTON, Row, StatTile, StatTiles, StatsGroup, Switch } from '@frameer/settings';
import { Btn, Confirm, Dialog, Field, FormError, RowButton, RowButtons, Tag } from '../kit';
import { useLoad, useSaving } from '../store';

function AddPersonDialog({ open, onClose, onAdded }: { open: boolean; onClose: () => void; onAdded: (p: Person) => void }) {
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [admin, setAdmin] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const reset = () => {
    setName('');
    setEmail('');
    setPassword('');
    setAdmin(false);
    setError('');
  };
  const submit = async (e?: FormEvent) => {
    e?.preventDefault();
    setBusy(true);
    setError('');
    try {
      const p = await reel.addPerson({ name: name.trim(), email: email.trim(), password, admin });
      onAdded(p);
      reset();
      onClose();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      title="Add a person"
      onClose={onClose}
      footer={
        <>
          <Btn onClick={onClose}>Cancel</Btn>
          <Btn variant="primary" busy={busy} disabled={!email.trim() || password.length < 8} onClick={() => void submit()}>
            Add
          </Btn>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" />
        <Field label="E-mail" type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" hint="They sign in with it." required />
        <Field label="Password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" hint="At least 8 characters. Tell them; they can change it in Account." required />
        <label className="reel-st-check">
          <Switch on={admin} onChange={setAdmin} label="Admin" />
          Admin: can change Settings
        </label>
        <FormError>{error}</FormError>
        <button type="submit" hidden />
      </form>
    </Dialog>
  );
}

function ResetPasswordDialog({ person, onClose }: { person: Person | null; onClose: () => void }) {
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const close = () => {
    setPassword('');
    setError('');
    onClose();
  };
  const submit = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!person) return;
    setBusy(true);
    setError('');
    try {
      await reel.updatePerson(person.id, { password });
      toast(`${person.name || person.email} has a new password.`);
      close();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={person !== null}
      title={`New password for ${person?.name || person?.email || ''}`}
      onClose={close}
      size="sm"
      footer={
        <>
          <Btn onClick={close}>Cancel</Btn>
          <Btn variant="primary" busy={busy} disabled={password.length < 8} onClick={() => void submit()}>
            Set password
          </Btn>
        </>
      }
    >
      <form onSubmit={(e) => void submit(e)}>
        <Field label="New password" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} hint="At least 8 characters. Their other sessions keep working until they sign out." />
        <FormError>{error}</FormError>
        <button type="submit" hidden />
      </form>
    </Dialog>
  );
}

const WEEK = 7 * 24 * 60 * 60 * 1000;

export function PeopleSection() {
  const { data, error, setData } = useLoad(reel.people);
  const myId = useAuth((s) => s.me?.person.id);
  const saving = useSaving();
  const [adding, setAdding] = useState(false);
  const [resetting, setResetting] = useState<Person | null>(null);
  const [removing, setRemoving] = useState<Person | null>(null);
  const [openedAt] = useState(() => Date.now());
  const suite = useSuiteInfo();
  const people = data?.people ?? [];
  const admins = people.filter((p) => p.admin || p.owner).length;
  const thisWeek = people.filter((p) => {
    const at = stamp(p.last_login_at);
    return at !== null && openedAt - at.getTime() < WEEK;
  }).length;

  const replace = (p: Person) => setData({ people: people.map((x) => (x.id === p.id ? p : x)) });
  const setAdmin = async (p: Person, admin: boolean) => {
    const out = await saving(() => reel.updatePerson(p.id, { admin }));
    if (out) replace(out);
  };

  return (
    <div className="space-y-6">
      {suite.managed ? <ManagedByYard href={`${suite.yardUrl}/people`} /> : null}
      {error ? <Note role="alert">{error}</Note> : null}
      <StatsGroup title="The household" testId="people-stats">
        <StatTiles columns={3} label="The household at a glance">
          <StatTile line="people" label="People" value={data ? people.length.toLocaleString() : '…'} testId="stat-people" />
          <StatTile line="shield" label="Admins" value={data ? admins.toLocaleString() : '…'} hint="Can change Settings" testId="stat-admins" />
          <StatTile line="usercheck" label="Signed in this week" value={data ? thisWeek.toLocaleString() : '…'} testId="stat-week" />
        </StatTiles>
      </StatsGroup>
      <Group
        title="People"
        action={
          suite.managed ? (
            <a href={`${suite.yardUrl}/people`} className={ROW_BUTTON}>
              Add person in Yard <span aria-hidden="true">↗</span>
            </a>
          ) : (
            <RowButton onClick={() => setAdding(true)}>Add a person</RowButton>
          )
        }
        foot={`Everyone can find, add and play titles; admins also change Settings. ${suite.managed ? 'Names, e-mails and roles come from Yard.' : 'The owner set Reel up in Yard and manages their own sign-in there.'}`}
      >
        {people.map((p) => (
          <Row
            key={p.id}
            line={p.owner || p.admin ? 'shield' : 'user'}
            label={
              <>
                {p.name || p.email}
                {p.owner ? <Tag>Owner</Tag> : p.admin ? <Tag>Admin</Tag> : null}
                {p.id === myId ? <Tag>You</Tag> : null}
              </>
            }
            name={p.name || p.email}
            hint={`${p.email}${p.last_login_at ? ` · signed in ${ago(p.last_login_at)}` : ' · not signed in yet'}`}
            stack
            control={
              !p.owner && !suite.managed ? (
                <RowButtons>
                  <RowButton onClick={() => void setAdmin(p, !p.admin)}>{p.admin ? 'Not an admin' : 'Make admin'}</RowButton>
                  <RowButton onClick={() => setResetting(p)}>Reset password</RowButton>
                  {p.id !== myId ? (
                    <RowButton danger onClick={() => setRemoving(p)}>
                      Remove
                    </RowButton>
                  ) : null}
                </RowButtons>
              ) : undefined
            }
          />
        ))}
      </Group>

      <AddPersonDialog open={adding} onClose={() => setAdding(false)} onAdded={(p) => setData({ people: [...people, p] })} />
      <ResetPasswordDialog person={resetting} onClose={() => setResetting(null)} />
      <Confirm
        open={removing !== null}
        title={`Remove ${removing?.name || removing?.email || ''}?`}
        confirmLabel="Remove"
        onClose={() => setRemoving(null)}
        onConfirm={async () => {
          if (!removing) return;
          await reel.removePerson(removing.id);
          setData({ people: people.filter((x) => x.id !== removing.id) });
          toast(`${removing.name || removing.email} was removed.`);
        }}
      >
        <p>They can no longer sign in. Titles they added stay in the library.</p>
      </Confirm>
    </div>
  );
}
