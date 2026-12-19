/**
 * @file ProfileDialog.tsx
 * @description Adding or editing a quality profile: its name, the qualities it allows (the ladder, best at the top,
 * each with its size limits in MB per minute of runtime, empty meaning the default shown), "Stop upgrading at",
 * upgrades on or off, the video codec it prefers (H.265 or AV1 over H.264, or any), the audio languages it accepts (any, or a set that may include the title's original language),
 * required and blocked words, preferred terms with scores, a minimum age, and whether it is the default. Delete is
 * here too, asked first; the server refuses while titles use the profile and its sentence is shown.
 * The ladder is grouped by resolution (4K, 1080p, 720p, SD, pre-release); a group with a chosen quality opens.
 * Rules: the cutoff is always one of the allowed qualities (choosing qualities moves it to the best one left when
 * needed). Ranking comes from the ladder, never from list order. A size limit with one side typed keeps the
 * default for the other, because 0 would mean "no bound".
 * Used by: QualitySection.
 */
import { useState } from 'react';
import { Segmented } from '@frameer/components/ui';
import { LineIcon } from '@frameer/icons';
import { reel } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { CodecPreference, Pref, Profile, QualityDef, SizeLimit } from '@/api/types';
import { Switch } from '@frameer/settings';
import { Btn, ChipsInput, Confirm, Dialog, Field, FormError } from '../kit';
import { LANGUAGES, languageName } from '../languages';

const PROFILE_LANGUAGES = ['original', ...LANGUAGES.map((l) => l.value)];

interface SizeDraft {
  min: string;
  max: string;
}

interface Props {
  profile: Profile | null;
  qualities: QualityDef[];
  onClose: () => void;
  onSaved: (p: Profile) => void;
  onRemoved: (id: string) => void;
}

const num = (s: string): number | null => {
  if (s.trim() === '') return null;
  const n = Number(s);
  return Number.isFinite(n) && n >= 0 ? n : null;
};

export function ProfileDialog({ profile, qualities, onClose, onSaved, onRemoved }: Props) {
  const editing = profile !== null;
  // Best first, as people think of it; the server ranks by the ladder whatever the order.
  const ladder = [...qualities].sort((a, b) => b.rank - a.rank);
  const [name, setName] = useState(profile?.name ?? '');
  const [allowed, setAllowed] = useState<Set<string>>(() => new Set(profile?.qualities ?? ['HDTV-1080p', 'WEBRip-1080p', 'WEBDL-1080p', 'Bluray-1080p']));
  const [cutoff, setCutoff] = useState(profile?.cutoff ?? 'WEBDL-1080p');
  const [upgrades, setUpgrades] = useState(profile?.upgrades ?? true);
  const [langMode, setLangMode] = useState<'any' | 'some'>(profile && profile.languages.length > 0 ? 'some' : 'any');
  const [languages, setLanguages] = useState<string[]>(profile?.languages ?? []);
  const [required, setRequired] = useState<string[]>(profile?.required ?? []);
  const [blocked, setBlocked] = useState<string[]>(profile?.blocked ?? []);
  const [preferred, setPreferred] = useState<Pref[]>(profile?.preferred ?? []);
  const [minAge, setMinAge] = useState(String(profile?.min_age_minutes ?? 0));
  const [isDefault, setIsDefault] = useState(profile?.is_default ?? false);
  const [codec, setCodec] = useState<CodecPreference>(profile?.codec ?? 'efficient');
  const [sizes, setSizes] = useState<Record<string, SizeDraft>>(() => {
    const out: Record<string, SizeDraft> = {};
    for (const [q, l] of Object.entries(profile?.sizes ?? {})) out[q] = { min: String(l.MinMBPerMin), max: String(l.MaxMBPerMin) };
    return out;
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [removing, setRemoving] = useState(false);

  const chosen = ladder.filter((q) => allowed.has(q.name));
  const toggleQuality = (q: string, on: boolean) => {
    const next = new Set(allowed);
    if (on) next.add(q);
    else next.delete(q);
    setAllowed(next);
    // Keep the cutoff among the allowed: the best one left when it was taken away, or the first one chosen.
    if (!next.has(cutoff)) {
      const best = ladder.find((x) => next.has(x.name));
      setCutoff(best ? best.name : '');
    }
  };
  const setSize = (q: string, side: keyof SizeDraft, v: string) => setSizes((s) => ({ ...s, [q]: { min: s[q]?.min ?? '', max: s[q]?.max ?? '', [side]: v } }));

  const body = (): Partial<Profile> => {
    const outSizes: Record<string, SizeLimit> = {};
    for (const q of chosen) {
      const d = sizes[q.name];
      if (!d) continue;
      const min = num(d.min);
      const max = num(d.max);
      if (min === null && max === null) continue;
      outSizes[q.name] = { MinMBPerMin: min ?? q.default_size.MinMBPerMin, MaxMBPerMin: max ?? q.default_size.MaxMBPerMin };
    }
    return {
      name: name.trim(),
      qualities: [...chosen].reverse().map((q) => q.name),
      cutoff,
      upgrades,
      languages: langMode === 'any' ? [] : languages,
      required,
      blocked,
      preferred: preferred.filter((p) => p.Term.trim() !== '').map((p) => ({ Term: p.Term.trim(), Score: p.Score })),
      min_age_minutes: Math.max(0, Math.round(num(minAge) ?? 0)),
      codec,
      sizes: outSizes,
      ...(isDefault && !profile?.is_default ? { is_default: true } : {}),
    };
  };

  const submit = async () => {
    setBusy(true);
    setError('');
    try {
      const out = editing ? await reel.updateProfile(profile.id, body()) : await reel.addProfile(body());
      onSaved(out);
      onClose();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Dialog
        open
        title={editing ? `Edit ${profile.name}` : 'New profile'}
        onClose={onClose}
        size="2xl"
        footer={
          <>
            {editing && !profile.is_default ? (
              <Btn variant="danger" className="mr-auto" onClick={() => setRemoving(true)}>
                Delete
              </Btn>
            ) : null}
            <Btn onClick={onClose}>Cancel</Btn>
            <Btn variant="primary" busy={busy} disabled={!name.trim() || chosen.length === 0} onClick={() => void submit()}>
              Save
            </Btn>
          </>
        }
      >
        <Field label="Name" value={name} onChange={(e) => setName(e.target.value)} placeholder="HD-1080p" />

        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-[12.5px] font-[550]">Qualities</legend>
          <p className="reel-st-hint m-0">
            Tick what this profile may download, best at the top. Sizes are MB per minute of runtime (a 45 minute episode at 4 to 130 is 180 MB to 5.7 GB);
            empty uses the default shown.
          </p>
          {groupLadder(ladder).map((g) => {
            const on = g.items.filter((q) => allowed.has(q.name)).length;
            return (
              <details key={g.label} className="reel-st-qgroup" open={on > 0 || undefined}>
                <summary>
                  <span className="reel-st-qgroup-name">{g.label}</span>
                  <span className="reel-st-qgroup-count">{on > 0 ? `${on} of ${g.items.length} chosen` : `${g.items.length} qualities`}</span>
                  <LineIcon name="chevrondown" size={14} inherit className="reel-st-qgroup-chev" />
                </summary>
                <div className="reel-st-ladder" role="group" aria-label={`${g.label}: allowed qualities and their size limits`}>
                  <span className="head">Quality</span>
                  <span className="head">Min</span>
                  <span className="head">Max</span>
                  {g.items.map((q) => (
                    <QualityLine
                      key={q.name}
                      q={q}
                      on={allowed.has(q.name)}
                      size={sizes[q.name]}
                      onToggle={(v) => toggleQuality(q.name, v)}
                      onSize={(side, v) => setSize(q.name, side, v)}
                    />
                  ))}
                </div>
              </details>
            );
          })}
        </fieldset>

        <div className="reel-st-grid2">
          <div className="reel-st-field">
            <label htmlFor="profile-cutoff">Stop upgrading at</label>
            <select id="profile-cutoff" className="reel-st-select" value={cutoff} onChange={(e) => setCutoff(e.target.value)} disabled={chosen.length === 0}>
              {chosen.map((q) => (
                <option key={q.name} value={q.name}>
                  {q.name}
                </option>
              ))}
            </select>
            <small className="reel-st-hint">Once a file is this good, Reel stops looking for a better one.</small>
          </div>
          <div className="reel-st-field">
            <span className="text-[12.5px] font-[550]" id="profile-upgrades">
              Upgrades
            </span>
            <span className="reel-st-check">
              <Switch on={upgrades} onChange={setUpgrades} label="Upgrades" />
              {upgrades ? 'Replace a file with a better release until the quality above' : 'Keep the first file that fits'}
            </span>
          </div>
        </div>

        <div className="reel-st-field">
          <span className="text-[12.5px] font-[550]">Video codec</span>
          <Segmented<CodecPreference>
            label="Video codec"
            options={[
              { id: 'efficient', label: 'Prefer H.265 or AV1' },
              { id: 'any', label: 'Any' },
            ]}
            value={codec}
            onChange={setCodec}
            className="reel-st-seg self-start"
          />
          <small className="reel-st-hint">
            {codec === 'efficient'
              ? 'Among releases of the same quality, H.265 (HEVC) or AV1 wins: about half the size of H.264 for the same picture. H.264 is still taken when nothing else is posted. It never beats a better quality, and a file you have is not replaced for its codec alone.'
              : 'The codec plays no part in choosing between releases.'}
          </small>
        </div>

        <div className="reel-st-field">
          <span className="text-[12.5px] font-[550]">Audio languages</span>
          <Segmented<'any' | 'some'>
            label="Audio languages"
            options={[
              { id: 'any', label: 'Any' },
              { id: 'some', label: 'Only these' },
            ]}
            value={langMode}
            onChange={setLangMode}
            className="reel-st-seg self-start"
          />
          {langMode === 'some' ? (
            <div className="reel-st-toggles" role="group" aria-label="Accepted languages">
              {PROFILE_LANGUAGES.map((code) => {
                const on = languages.includes(code);
                return (
                  <button key={code} type="button" className="reel-st-toggle" aria-pressed={on} onClick={() => setLanguages(on ? languages.filter((l) => l !== code) : [...languages, code])}>
                    {languageName(code)}
                  </button>
                );
              })}
            </div>
          ) : null}
          <small className="reel-st-hint">Original is the language the title was made in. A release without a language tag counts as the original.</small>
        </div>

        <div className="reel-st-grid2">
          <ChipsInput label="Required words" values={required} onChange={setRequired} placeholder="Type and press Enter" hint="A release must contain at least one of these." />
          <ChipsInput label="Blocked words" values={blocked} onChange={setBlocked} placeholder="Type and press Enter" hint="A release with any of these is never taken." />
        </div>

        <PreferredEditor value={preferred} onChange={setPreferred} />

        <div className="reel-st-grid2">
          <Field
            label="Minimum age (minutes)"
            type="number"
            min={0}
            value={minAge}
            onChange={(e) => setMinAge(e.target.value)}
            hint="Wait this long after a release is posted, so a better one or a fixed post can turn up. 0 takes it at once."
          />
          <div className="reel-st-field">
            <span className="text-[12.5px] font-[550]" id="profile-default">
              Default profile
            </span>
            <span className="reel-st-check">
              <Switch on={isDefault} onChange={setIsDefault} label="Default profile" disabled={profile?.is_default} />
              {profile?.is_default ? 'New titles get this profile. Make another the default to change that.' : 'Give new titles this profile'}
            </span>
          </div>
        </div>

        <FormError>{error}</FormError>
      </Dialog>
      {editing ? (
        <Confirm
          open={removing}
          title={`Delete ${profile.name}?`}
          confirmLabel="Delete"
          onClose={() => setRemoving(false)}
          onConfirm={async () => {
            await reel.removeProfile(profile.id);
            onRemoved(profile.id);
            onClose();
          }}
        >
          <p>Titles that use it must get another profile first.</p>
        </Confirm>
      ) : null}
    </>
  );
}

function QualityLine({ q, on, size, onToggle, onSize }: { q: QualityDef; on: boolean; size: SizeDraft | undefined; onToggle: (v: boolean) => void; onSize: (side: keyof SizeDraft, v: string) => void }) {
  return (
    <>
      <label>
        <input type="checkbox" checked={on} onChange={(e) => onToggle(e.target.checked)} />
        {q.name}
      </label>
      <input
        className="reel-st-input small num"
        type="number"
        min={0}
        aria-label={`${q.name} minimum MB per minute`}
        placeholder={String(q.default_size.MinMBPerMin)}
        value={size?.min ?? ''}
        disabled={!on}
        onChange={(e) => onSize('min', e.target.value)}
      />
      <input
        className="reel-st-input small num"
        type="number"
        min={0}
        aria-label={`${q.name} maximum MB per minute`}
        placeholder={String(q.default_size.MaxMBPerMin)}
        value={size?.max ?? ''}
        disabled={!on}
        onChange={(e) => onSize('max', e.target.value)}
      />
    </>
  );
}

/** Preferred terms: a word or a fact ("group:NTb", "hdr:dv") with a score; higher scores win among equal qualities. */
function PreferredEditor({ value, onChange }: { value: Pref[]; onChange: (v: Pref[]) => void }) {
  const set = (i: number, p: Partial<Pref>) => onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x)));
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-[12.5px] font-[550]">Preferred terms</legend>
      <p className="reel-st-hint m-0">
        Among releases of the same quality, the highest total score wins; a negative score counts against. A term is a word in the name, or a fact: group:NTb,
        service:ATVP, hdr:dv, codec:h265, audio:atmos, source:webdl, edition:Extended, lang:nl.
      </p>
      {value.length > 0 ? (
        <ul className="reel-st-order">
          {value.map((p, i) => (
            <li key={i}>
              <input className="reel-st-input mono grow" aria-label={`Term ${i + 1}`} value={p.Term} placeholder="hdr:dv" onChange={(e) => set(i, { Term: e.target.value })} />
              <input
                className="reel-st-input small num"
                type="number"
                aria-label={`Score of term ${i + 1}`}
                value={String(p.Score)}
                onChange={(e) => set(i, { Score: Math.round(Number(e.target.value) || 0) })}
              />
              <button type="button" className="reel-st-icon" aria-label={`Remove term ${p.Term || i + 1}`} onClick={() => onChange(value.filter((_, j) => j !== i))}>
                <LineIcon name="close" size={14} inherit />
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      <div>
        <Btn icon="plus" variant="quiet" onClick={() => onChange([...value, { Term: '', Score: 10 }])}>
          Add a term
        </Btn>
      </div>
    </fieldset>
  );
}

/** The ladder in groups people think in, best first: 4K, 1080p, 720p, SD, then pre-release copies. */
function groupLadder(ladder: QualityDef[]): { label: string; items: QualityDef[] }[] {
  const groups: { label: string; test: (n: string) => boolean }[] = [
    { label: '4K (2160p)', test: (n) => n.includes('2160p') },
    { label: '1080p', test: (n) => n.includes('1080p') },
    { label: '720p', test: (n) => n.includes('720p') },
    { label: 'SD (480p, DVD, TV)', test: (n) => n.includes('480p') || n === 'DVD' || n === 'SDTV' },
    { label: 'Pre-release (cam, telesync)', test: () => true },
  ];
  const left = [...ladder];
  return groups
    .map((g) => {
      const items = left.filter((q) => g.test(q.name));
      items.forEach((q) => left.splice(left.indexOf(q), 1));
      return { label: g.label, items };
    })
    .filter((g) => g.items.length > 0);
}
