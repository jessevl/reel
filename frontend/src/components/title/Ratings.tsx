/**
 * @file Ratings.tsx
 * @description The scores in a title's hero: TMDB's always (when it has votes), then IMDb with its votes, Rotten
 * Tomatoes' critics and Metacritic from OMDb when the household set an OMDb key (Settings › Services). Each is a small
 * pill with the service's name as a coloured text mark, never a logo. OMDb has no audience score, so there is none.
 * The scores load after the page; a missing one is simply left out.
 * Used by: TitleHero, OutsideTitle (through HeroShell).
 */
import { shortCount, useScores } from './scores';

function Pill({ mark, tone, value, sub, label }: { mark: string; tone: string; value: string; sub?: string; label: string }) {
  return (
    <li className="ti-rating" aria-label={label}>
      <span className={`ti-rating-mark ${tone}`} aria-hidden="true">
        {mark}
      </span>
      <span className="ti-rating-value" aria-hidden="true">
        {value}
      </span>
      {sub && (
        <span className="ti-rating-sub" aria-hidden="true">
          {sub}
        </span>
      )}
    </li>
  );
}

export function RatingPills({ tmdb, votes, imdbId }: { tmdb: number; votes: number; imdbId?: string }) {
  const scores = useScores(imdbId);
  const found = scores?.found ? scores : null;
  const pills = [];
  if (tmdb > 0) pills.push(<Pill key="tmdb" mark="TMDB" tone="tmdb" value={tmdb.toFixed(1)} label={`TMDB ${tmdb.toFixed(1)} out of 10${votes ? `, ${votes.toLocaleString('en-GB')} votes` : ''}`} />);
  if (found && found.imdb_rating > 0)
    pills.push(
      <Pill
        key="imdb"
        mark="IMDb"
        tone="imdb"
        value={found.imdb_rating.toFixed(1)}
        sub={found.imdb_votes > 0 ? `${shortCount(found.imdb_votes)} votes` : undefined}
        label={`IMDb ${found.imdb_rating.toFixed(1)} out of 10${found.imdb_votes ? `, ${found.imdb_votes.toLocaleString('en-GB')} votes` : ''}`}
      />,
    );
  if (found && found.rotten_tomatoes > 0)
    pills.push(<Pill key="rt" mark="RT" tone="rt" value={`${found.rotten_tomatoes}%`} sub="critics" label={`Rotten Tomatoes critics ${found.rotten_tomatoes}%`} />);
  if (found && found.metacritic > 0) pills.push(<Pill key="mc" mark="MC" tone="mc" value={String(found.metacritic)} sub="Metacritic" label={`Metacritic ${found.metacritic} out of 100`} />);
  if (pills.length === 0) return null;
  return (
    <ul className="ti-ratings" aria-label="Ratings">
      {pills}
    </ul>
  );
}
