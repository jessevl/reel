/**
 * @file SubtitlesSection.tsx
 * @description Settings › Subtitles (admins, Frameer's settings kit): whether Reel fetches subtitles and the languages it
 * fetches in order of preference (each row moves up, down or out; Add a language under them), the sites it asks
 * (OpenSubtitles with a key; Podnapisi and Gestdown without one) each with its state in words and a switch, the pass
 * marks, and the OpenSubtitles account (API key, username, password) with a Test.
 * Rules: each change to the languages saves the whole ordered list (`subtitles.languages`); the key and password are
 * secrets (Set or Not set, replaced by typing a new one). Test signs in with what is saved.
 * Used by: SettingsScreen.
 */
import { useCallback, useEffect, useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { StatusWord } from '@frameer/components/ui';
import { Group, Note, Row, SelectRow, Switch, SwitchRow, TextRow } from '@frameer/settings';
import { reel, reelSubtitles } from '@/api/reel';
import type { SubtitleSite } from '@/api/types';
import { siteState } from '@/components/subtitles/words';
import { NumberRow, SecretRow, TestRow } from '../kit';
import { useSystemSettings } from '../store';
import { useUnsavedText } from '../unsaved';
import { LANGUAGES, languageName } from '../languages';

const TONE = { available: 'ok', wanted: 'warn', failed: 'bad', muted: 'quiet' } as const;

function IconButton({ label, icon, disabled, onClick }: { label: string; icon: 'chevronup' | 'chevrondown' | 'close'; disabled?: boolean; onClick: () => void }) {
  return (
    <button type="button" className="reel-st-icon" aria-label={label} disabled={disabled} onClick={onClick}>
      <LineIcon name={icon} size={15} inherit />
    </button>
  );
}

export function SubtitlesSection() {
  const { read, save, saveText, error } = useSystemSettings();
  const enabled = read.bool('subtitles.enabled', true);
  const langs = read.strings('subtitles.languages', ['en']);
  const setLangs = (next: string[]) => void save({ 'subtitles.languages': next });
  const move = (i: number, by: number) => {
    const next = [...langs];
    const [item] = next.splice(i, 1);
    if (item === undefined) return;
    next.splice(i + by, 0, item);
    setLangs(next);
  };
  const addable = LANGUAGES.filter((l) => !langs.includes(l.value));
  const accountReady = read.isSet('opensubtitles.api_key');
  const [sites, setSites] = useState<SubtitleSite[] | null>(null);
  const loadSites = useCallback(() => {
    reelSubtitles.sites().then(
      (r) => setSites(r.sites),
      () => setSites([]),
    );
  }, []);
  useEffect(loadSites, [loadSites]);
  // Saves, then reads the sites' states again (a key or a switch changes them).
  const saveAndRefresh = (values: Record<string, unknown>) => void save(values).then(loadSites);
  const saveTextAndRefresh = async (values: Record<string, unknown>) => {
    await saveText(values);
    loadSites();
  };

  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      <Group title="Fetching" foot="New files are looked for at once, then every 12 hours for a week for a better one.">
        <SwitchRow line="download" label="Fetch subtitles" hint="For files without them in the languages below." on={enabled} onChange={(v) => void save({ 'subtitles.enabled': v })} />
      </Group>

      <Group title="Languages" foot="Tried in this order. Players pick from what is there.">
        {langs.map((code, i) => (
          <Row
            key={code}
            lead={
              <span aria-hidden="true" className="inline-grid h-7 w-7 flex-none place-items-center rounded-[9px] bg-[var(--paper-3)] text-[12.5px] font-semibold tabular-nums text-[var(--ink-2)]">
                {i + 1}
              </span>
            }
            label={languageName(code)}
            control={
              <span className="flex flex-none items-center gap-0.5">
                <IconButton label={`Move ${languageName(code)} up`} icon="chevronup" disabled={i === 0} onClick={() => move(i, -1)} />
                <IconButton label={`Move ${languageName(code)} down`} icon="chevrondown" disabled={i === langs.length - 1} onClick={() => move(i, 1)} />
                <IconButton label={`Remove ${languageName(code)}`} icon="close" onClick={() => setLangs(langs.filter((l) => l !== code))} />
              </span>
            }
          />
        ))}
        {addable.length ? (
          <SelectRow
            line="plus"
            label="Add a language"
            value=""
            placeholder="Choose…"
            options={addable}
            onChange={(v) => {
              if (v) setLangs([...langs, v]);
            }}
          />
        ) : null}
      </Group>

      <Group title="Sites">
        {sites === null ? (
          <Row line="loader" label="Reading the sites…" />
        ) : sites.length === 0 ? (
          <Row line="warning" label="The list of sites did not load." />
        ) : (
          sites.map((site) => {
            const st = siteState(site.state);
            return (
              <Row
                key={site.id}
                line="globe"
                label={site.name}
                hint={
                  <span className="whitespace-normal">
                    <StatusWord tone={TONE[st.chip]}>{st.label}</StatusWord>
                    {site.note ? ` · ${site.note}` : ''}
                  </span>
                }
                control={<Switch label={`Use ${site.name}`} on={site.enabled} onChange={(v) => saveAndRefresh({ [`subtitles.sites.${site.id}`]: v })} />}
              />
            );
          })
        )}
      </Group>

      <Group title="Pass marks" foot="Every subtitle gets a score out of 100. Above the pass mark Reel takes the best one itself; below it, it waits in Activity › Subtitles.">
        <NumberRow line="film" label="Films" value={read.num('subtitles.pass_mark_film', 70)} min={0} max={100} step={5} onCommit={(v) => void save({ 'subtitles.pass_mark_film': v })} />
        <NumberRow line="videos" label="Episodes" value={read.num('subtitles.pass_mark_episode', 90)} min={0} max={100} step={5} onCommit={(v) => void save({ 'subtitles.pass_mark_episode': v })} />
      </Group>

      <Group
        title="OpenSubtitles"
        foot={
          <>
            Matches subtitles to the file itself. Make a free account, then an API consumer at{' '}
            <a href="https://www.opensubtitles.com/consumers" target="_blank" rel="noreferrer" className="text-[var(--coral-ink)] underline underline-offset-2">
              opensubtitles.com/consumers
            </a>
            .
          </>
        }
      >
        <SecretRow label="API key" isSet={accountReady} clearable onSave={(v) => saveTextAndRefresh({ 'opensubtitles.api_key': v })} />
        <TextRow line="user" label="Username" value={read.str('opensubtitles.username')} allowEmpty autoComplete="off" useUnsaved={useUnsavedText} dirtyKey="opensubs-user" onSave={(v) => saveTextAndRefresh({ 'opensubtitles.username': v })} />
        <SecretRow line="lock" label="Password" isSet={read.isSet('opensubtitles.password')} clearable onSave={(v) => saveTextAndRefresh({ 'opensubtitles.password': v })} />
        <TestRow
          label="Check the account"
          hint="Signs in with the key, username and password as saved."
          disabled={!accountReady}
          run={async () => {
            await reel.testService('opensubtitles');
            return 'OpenSubtitles accepts the account';
          }}
        />
      </Group>
    </div>
  );
}
