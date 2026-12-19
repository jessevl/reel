/**
 * @file TvsSection.tsx
 * @description Settings › TVs (admins, Frameer's settings kit): the TVs Reel can play on by itself (Play on TV, over AirPlay). A TV is paired once: Reel finds the Apple
 * TVs on the home network (or takes an address typed by hand), the TV shows a four-digit code, and typing it here
 * completes the pairing. From then on the player's Play on TV button works from any browser or phone. Also here:
 * the address TVs fetch the stream from, for the case where the TV cannot use the one in the browser's bar.
 * Rules: a wrong code ends that pairing (the TV shows a new code on the next try), so the dialog offers "Show a new
 * code" instead of a second guess; removing a TV asks first; the pairing keys never reach this page.
 * Used by: SettingsScreen.
 */
import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { FIELD, Group, Note, Row, SAVE_BUTTON, TextRow } from '@frameer/settings';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { TvDevice, TvFound } from '@/api/types';
import { Btn, Confirm, Dialog, Field, FormError, RowButton } from '../kit';
import { useUnsavedText } from '../unsaved';
import { useLoad, useSystemSettings } from '../store';

/** "AppleTV11,1" as people say it. */
function modelName(model: string): string {
  if (model.startsWith('AppleTV')) return 'Apple TV';
  if (/^Mac/.test(model)) return 'Mac';
  return model || 'AirPlay TV';
}

/** The pairing dialog: start (the TV shows its code), then the code. */
function PairDialog({ tv, onClose, onPaired }: { tv: Pick<TvFound, 'name' | 'model' | 'address' | 'device_id'> | null; onClose: () => void; onPaired: () => void }) {
  const [pairingId, setPairingId] = useState('');
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const started = useRef('');

  const start = useCallback(async () => {
    if (!tv) return;
    setBusy(true);
    setError('');
    setCode('');
    setPairingId('');
    try {
      setPairingId((await reel.tvPair(tv)).pairing_id);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  }, [tv]);

  // Opening the dialog for a TV makes that TV show its code, once.
  useEffect(() => {
    if (!tv) {
      started.current = '';
      return;
    }
    if (started.current === tv.address) return;
    started.current = tv.address;
    void start();
  }, [tv, start]);

  const finish = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!pairingId || code.trim().length < 4) return;
    setBusy(true);
    setError('');
    try {
      await reel.tvPairFinish(pairingId, code.trim());
      onPaired();
      onClose();
    } catch (err) {
      // A refused code ends the pairing on the TV; a new one needs a new code.
      setPairingId('');
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const name = tv?.name || 'the TV';
  return (
    <Dialog
      open={tv !== null}
      title={`Pair ${name}`}
      onClose={onClose}
      size="sm"
      footer={
        <>
          <Btn onClick={onClose}>Cancel</Btn>
          {pairingId ? (
            <Btn variant="primary" busy={busy} disabled={code.trim().length < 4} onClick={() => void finish()}>
              Pair
            </Btn>
          ) : (
            <Btn variant="primary" busy={busy} onClick={() => void start()}>
              Show a new code
            </Btn>
          )}
        </>
      }
    >
      <form onSubmit={(e) => void finish(e)} className="flex flex-col gap-3">
        {pairingId ? (
          <>
            <p className="m-0">{name} now shows a four-digit code. Type it here.</p>
            <Field
              label="Code on the TV"
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 8))}
              inputMode="numeric"
              autoComplete="one-time-code"
              autoFocus
              mono
            />
          </>
        ) : busy ? (
          <p className="m-0">Asking {name} to show a code…</p>
        ) : null}
        <FormError>{error}</FormError>
        <button type="submit" hidden />
      </form>
    </Dialog>
  );
}

/** A TV's row: its name, model and address, and what it plays now. */
function tvHint(tv: Pick<TvFound, 'model' | 'address'> & { now?: TvDevice['now'] }) {
  const where = `${modelName(tv.model)} · ${tv.address.replace(/:7000$/, '')}`;
  if (!tv.now) return where;
  return `${where} · playing ${tv.now.item.title}${tv.now.item.subtitle ? ` · ${tv.now.item.subtitle}` : ''}, started by ${tv.now.by}`;
}

/** Add by address: a row that opens in place to the address field and Pair. */
function AddByAddress({ onPair }: { onPair: (address: string) => void }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [address, setAddress] = useState('');
  return (
    <Row line="plus" label="Add by address" hint="The TV's address, from its Network settings." open={open} onOpenChange={setOpen}>
      <form
        className="space-y-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (!address.trim()) return;
          onPair(address.trim());
          setAddress('');
          setOpen(false);
        }}
      >
        <label htmlFor={id} className="block text-[12.5px] font-medium text-[var(--ink-2)]">
          The TV's address
        </label>
        <div className="flex items-center gap-2 max-sm:flex-col max-sm:items-stretch">
          <input id={id} className={`${FIELD} font-mono`} value={address} onChange={(e) => setAddress(e.target.value)} placeholder="192.168.1.20" spellCheck={false} autoComplete="off" />
          <button type="submit" className={SAVE_BUTTON} disabled={!address.trim()}>
            Pair
          </button>
        </div>
      </form>
    </Row>
  );
}

export function TvsSection() {
  const { read, saveText, error: saveError } = useSystemSettings();
  const paired = useLoad(reel.tvs);
  const seen = useLoad(reel.tvFind);
  const [pairing, setPairing] = useState<Pick<TvFound, 'name' | 'model' | 'address' | 'device_id'> | null>(null);
  const [removing, setRemoving] = useState<TvDevice | null>(null);
  const tvs = paired.data?.devices ?? null;
  const found = seen.data?.found ?? null;
  const finding = seen.loading;
  const error = paired.error || seen.error;
  const unpaired = (found ?? []).filter((f) => !f.paired);

  return (
    <div className="space-y-6">
      {saveError || error ? <Note role="alert">{saveError || error}</Note> : null}

      <Group title="Paired" foot="A paired TV gives the player a Play on TV button, from any browser or phone.">
        {tvs && tvs.length === 0 ? <Row line="monitor" label="No TV is paired yet." hint="Pair one below." /> : null}
        {(tvs ?? []).map((tv) => (
          <Row
            key={tv.id}
            line="monitor"
            label={tv.name}
            hint={<span className="whitespace-normal">{tvHint(tv)}</span>}
            control={
              <RowButton danger onClick={() => setRemoving(tv)} aria-label={`Remove ${tv.name}`}>
                Remove
              </RowButton>
            }
          />
        ))}
      </Group>

      <Group
        title="On your network"
        action={
          <RowButton busy={finding} onClick={() => seen.reload()}>
            {finding ? 'Looking…' : 'Look again'}
          </RowButton>
        }
      >
        {found && unpaired.length === 0 && !finding ? (
          <Row line="wifioff" label={found.length > 0 ? 'Every TV Reel can see is paired.' : 'Reel sees no Apple TV.'} hint={found.length > 0 ? undefined : 'Wake the TV and look again, or add it by its address.'} />
        ) : null}
        {unpaired.map((f) => (
          <Row
            key={f.device_id || f.address}
            line="monitor"
            label={f.name}
            hint={tvHint(f)}
            control={
              <button type="button" className={SAVE_BUTTON} onClick={() => setPairing(f)} aria-label={`Pair ${f.name}`}>
                Pair
              </button>
            }
          />
        ))}
        <AddByAddress onPair={(address) => setPairing({ name: '', model: '', address, device_id: '' })} />
      </Group>

      <Group title="How the TV reaches Reel" foot="The TV fetches the film from Reel itself, at the address in your browser's bar (plain http for a home name or number). Fill this in only when the TV needs another address.">
        <TextRow
          line="link"
          label="Address for TVs"
          hint="Empty: the browser's address."
          value={read.str('tv.reel_address')}
          display={read.str('tv.reel_address') || "The browser's"}
          placeholder="http://reel.local"
          type="url"
          allowEmpty
          useUnsaved={useUnsavedText}
          dirtyKey="tv-address"
          onSave={(v) => saveText({ 'tv.reel_address': v })}
        />
      </Group>

      <PairDialog
        tv={pairing}
        onClose={() => setPairing(null)}
        onPaired={() => {
          paired.reload();
          seen.reload();
        }}
      />
      <Confirm
        open={removing !== null}
        title={`Remove ${removing?.name ?? 'this TV'}?`}
        confirmLabel="Remove"
        onConfirm={async () => {
          if (!removing) return;
          await reel.tvForget(removing.id);
          paired.reload();
          seen.reload();
        }}
        onClose={() => setRemoving(null)}
      >
        Reel will no longer be able to play on it. What it is playing now stops. You can pair it again at any time.
      </Confirm>
    </div>
  );
}
