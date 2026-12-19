/**
 * @file Setup.tsx
 * @description What a new install still needs before Tonight can fill up: a TMDB key (titles and pictures), SABnzbd
 * (downloads) and an indexer (releases). Each missing service links to its Settings section for people who manage Reel; others are told to ask.
 * Large as Tonight's empty state, compact as a note above the shelves once there is something to show.
 * Used by: TonightScreen.
 */
import { Link } from '@tanstack/react-router';
import clsx from 'clsx';
import { LineIcon } from '@frameer/icons';
import { STEPS, type Health } from './health';

export function SetupCard({ health, admin, compact }: { health: Health; admin: boolean; compact: boolean }) {
  const missing = STEPS.filter((s) => !health.services[s.id]).length;
  return (
    <section className={clsx('tn-setup', compact && 'compact')} aria-labelledby="tn-setup-h">
      <div>
        <h2 id="tn-setup-h">{compact ? `Reel is not fully set up: ${missing === 1 ? 'one step' : `${missing} steps`} left` : 'Set up Reel'}</h2>
        {!compact && (
          <p>
            Three things and Reel can find, download and play. {admin ? 'Each takes a minute in Settings.' : 'Ask whoever manages Reel to finish them in Settings.'}
          </p>
        )}
      </div>
      <ul className="tn-steps">
        {STEPS.map((s) => {
          const done = health.services[s.id];
          const body = (
            <>
              <span className={clsx('tn-step-mark', done && 'done')} aria-hidden="true">
                {done ? <LineIcon name="check" size={14} inherit /> : null}
              </span>
              <span className="min-w-0">
                <b>{s.label}</b> <span className="tn-step-why">{s.why}</span>
              </span>
              <span className="tn-step-state">{done ? 'Set up' : admin ? 'Set up now' : 'Not set up'}</span>
            </>
          );
          return (
            <li key={s.id}>
              {!done && admin ? (
                <Link to="/settings/$section" params={{ section: s.section }} className="tn-step todo">
                  {body}
                </Link>
              ) : (
                <div className={clsx('tn-step', !done && 'todo')}>{body}</div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
