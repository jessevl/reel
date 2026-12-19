/**
 * @file AboutSection.tsx
 * @description Settings › About, for everyone (Frameer's settings kit): Reel's version, server and licence, what it keeps
 * on the server as statistics tiles (the picture cache, the database, and the library's own files for scale), and
 * TMDB's attribution, which TMDB's terms ask every app using its API to show.
 * Used by: SettingsScreen.
 */
import { Group, Note, Row, StatTile, StatTiles, StatsGroup } from '@frameer/settings';
import { reel } from '@/api/reel';
import { bytes } from '@/lib/format';
import { useLoad } from '../store';

export function AboutSection() {
  const storage = useLoad(reel.storage);
  const library = useLoad(reel.libraryStats);
  const s = storage.data;
  const l = library.data;
  return (
    <div className="space-y-6">
      <Group title="Reel">
        <Row line="info" label="Version" value={import.meta.env.VITE_APP_VERSION ?? 'dev'} />
        <Row line="server" label="Server" value={window.location.host} />
        <Row line="file" label="Licence" value="AGPL-3.0" />
      </Group>

      <StatsGroup title="On the server" foot="Posters and backdrops are kept after they are first shown, so the app stays quick." testId="storage-stats">
        {storage.error ? <Note role="alert">{storage.error}</Note> : null}
        <StatTiles columns={3} label="Storage at a glance">
          <StatTile line="photos" label="Pictures cache" value={s ? bytes(s.pictures_bytes) : '…'} hint={s ? `${s.pictures.toLocaleString()} pictures` : undefined} testId="stat-pictures" />
          <StatTile line="database" label="Database" value={s ? bytes(s.database_bytes) : '…'} testId="stat-database" />
          {l ? <StatTile line="drive" label="Library files" value={bytes(l.bytes)} hint={`${l.files.toLocaleString()} files`} testId="stat-library" /> : null}
        </StatTiles>
      </StatsGroup>

      <Group title="Credits">
        <Row
          line="globe"
          label="TMDB"
          hint={<span className="whitespace-normal">Titles, pictures and streaming information. This product uses the TMDB API but is not endorsed or certified by TMDB.</span>}
          href="https://www.themoviedb.org"
          external
        />
      </Group>
    </div>
  );
}
