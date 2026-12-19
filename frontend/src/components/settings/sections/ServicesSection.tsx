/**
 * @file ServicesSection.tsx
 * @description Settings › Services (admins, Frameer's settings kit): TMDB (the API key Reel cannot work without, the
 * language titles and summaries are read in, the region for release dates and streaming services), OMDb (an optional
 * key for IMDb, Rotten Tomatoes and Metacritic scores on title pages) and Trakt (an optional client id for following
 * public Trakt lists), each a group with its key, a Test of the saved key, and one line saying where to get one.
 * Rules: keys are secrets: shown as Set or Not set, replaced by pasting a new one, never read back. Test checks the
 * key as saved.
 * Used by: SettingsScreen.
 */
import { Group, Note, SelectRow } from '@frameer/settings';
import { reel } from '@/api/reel';
import { SecretRow, TestRow } from '../kit';
import { useSystemSettings } from '../store';
import { METADATA_LANGUAGES, REGIONS } from '../languages';

function Where({ href, label, after }: { href: string; label: string; after?: string }) {
  return (
    <>
      Get one at{' '}
      <a href={href} target="_blank" rel="noreferrer" className="text-[var(--coral-ink)] underline underline-offset-2">
        {label}
      </a>
      {after ?? '.'}
    </>
  );
}

export function ServicesSection() {
  const { read, save, saveText, error } = useSystemSettings();
  const tmdbSet = read.isSet('tmdb.api_key');
  const omdbSet = read.isSet('omdb.api_key');
  const traktSet = read.isSet('trakt.client_id');
  return (
    <div className="space-y-6">
      {error ? <Note role="alert">{error}</Note> : null}
      <Group title="TMDB" foot={<Where href="https://www.themoviedb.org/settings/api" label="themoviedb.org/settings/api" after=" (free): the API key, not the read access token." />}>
        <SecretRow label="API key" hint="Discover, adding titles and the scan need it." isSet={tmdbSet} required onSave={(v) => saveText({ 'tmdb.api_key': v })} />
        <TestRow label="Check the key" disabled={!tmdbSet} run={async () => {
          await reel.testService('tmdb');
          return 'TMDB accepts the key';
        }} />
        <SelectRow line="globe" label="Language" hint="Titles, summaries and posters." value={read.str('tmdb.language', 'en-US')} options={METADATA_LANGUAGES} onChange={(v) => void save({ 'tmdb.language': v })} />
        <SelectRow line="places" label="Region" hint="Release dates, age ratings and streaming services." value={read.str('tmdb.region', 'US')} options={REGIONS} onChange={(v) => void save({ 'tmdb.region': v })} />
      </Group>

      <Group title="OMDb ratings" foot={<Where href="https://www.omdbapi.com/apikey.aspx" label="omdbapi.com/apikey.aspx" after=" (1,000 lookups a day free). Without it, title pages show TMDB's rating only." />}>
        <SecretRow label="API key" hint="IMDb, Rotten Tomatoes and Metacritic on title pages." isSet={omdbSet} clearable onSave={(v) => saveText({ 'omdb.api_key': v })} />
        <TestRow label="Check the key" disabled={!omdbSet} run={async () => {
          await reel.testOMDb();
          return 'OMDb accepts the key';
        }} />
      </Group>

      <Group title="Trakt" foot={<Where href="https://trakt.tv/oauth/applications" label="trakt.tv/oauth/applications" after=": make an application (any redirect address) and paste its Client ID." />}>
        <SecretRow label="Client ID" hint="Only to follow public Trakt lists." isSet={traktSet} clearable onSave={(v) => saveText({ 'trakt.client_id': v })} />
        <TestRow label="Check the client ID" disabled={!traktSet} run={async () => {
          await reel.testService('trakt');
          return 'Set up. Adding a list shows whether Trakt accepts it.';
        }} />
      </Group>
    </div>
  );
}
