/**
 * @file HealthLine.tsx
 * @description Tonight's one line about Reel's health, for admins while something needs them: the first problem in a
 * few words and where it is fixed ("OpenSubtitles refused its key · Settings › Subtitles"), the whole line opening
 * Settings › Health. Nothing for everyone else, and nothing while all is well.
 * Used by: TonightScreen (above the shelves).
 */
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { fixOf } from './fix';
import { useHealthSummary } from './store';
import './health.css';

export function HealthLine() {
  const { needsYou, first } = useHealthSummary();
  if (needsYou === 0 || !first) return null;
  const what = first.short || `${first.name} needs a look`;
  const where = fixOf(first);
  const more = needsYou > 1 ? ` and ${needsYou - 1} more` : '';
  return (
    <Link to="/settings/$section" params={{ section: 'health' }} className="hl-line" data-tone={first.state}>
      <span className="hl-line-mark" aria-hidden="true">
        <LineIcon name="warning" size={16} inherit />
      </span>
      <span className="hl-line-text">
        {what.charAt(0).toUpperCase() + what.slice(1)}
        {more ? <span className="hl-line-more">{more}</span> : null}
        {where ? <span className="hl-line-more"> · {where.label}</span> : null}
      </span>
      <span className="hl-line-where">Health</span>
    </Link>
  );
}
