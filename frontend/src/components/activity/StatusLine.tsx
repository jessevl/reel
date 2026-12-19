/**
 * @file StatusLine.tsx
 * @description The line at the top of Activity that says whether downloads can move at all: SABnzbd's state (speed,
 * what is left, paused, not set up, not answering), indexers that fail with their last error, and a poll that failed.
 * Each problem links to the Settings section that fixes it, because the person reading it is the one who can.
 *
 * Rules: only the count and SABnzbd's state sit in the polite live region; the speed and time left change on every
 * 5 s poll and would make a screen reader talk without pause, so they stay outside it. Problems are in the "bad" ink,
 * never coral (coral is for actions and progress).
 * Used by: ActivityScreen.
 */
import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import type { Activity } from '@/api/types';
import { bytes, eta } from '@/lib/format';

const LINK = 'font-medium text-[var(--coral-ink)] underline-offset-2 hover:underline';

function SettingsLink({ section, label }: { section: 'downloads' | 'indexers'; label: string }) {
  return (
    <Link to="/settings/$section" params={{ section }} className={LINK}>
      Settings › {label}
    </Link>
  );
}

function Problem({ children }: { children: ReactNode }) {
  return (
    <p className="m-0 flex items-start gap-2 text-[13px] text-[var(--reel-bad)]">
      <LineIcon name="warning" size={16} className="mt-px flex-none" inherit />
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

export function StatusLine({ activity, pollError }: { activity: Activity; pollError: string }) {
  const sab = activity.sabnzbd;
  const n = activity.active.length;
  const count = n === 0 ? 'Nothing on its way' : `${n} on ${n === 1 ? 'its' : 'their'} way`;

  let state: ReactNode;
  let detail = '';
  if (!sab.configured) {
    state = (
      <>
        SABnzbd is not set up — <SettingsLink section="downloads" label="Downloads" />
      </>
    );
  } else if (sab.ok === false) {
    state = <span className="text-[var(--reel-bad)]">{sab.error || 'SABnzbd did not answer.'}</span>;
  } else if (sab.paused) {
    state = 'SABnzbd is paused';
  } else {
    const parts: string[] = [];
    if (sab.speed_bytes) parts.push(`${bytes(sab.speed_bytes)}/s`);
    if (sab.left_bytes) parts.push(`${bytes(sab.left_bytes)} left`);
    const time = eta(sab.time_left_seconds ?? 0);
    if (time && n > 0) parts.push(time);
    detail = parts.join(' · ');
  }

  return (
    <section aria-label="Download status" className="grid gap-1.5">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13.5px] text-[var(--ink-2)]">
        <LineIcon name="download" size={18} style={{ color: n > 0 ? 'var(--coral)' : undefined }} />
        <span aria-live="polite" className="text-[var(--ink)]">
          {count}
          {state && <> · {state}</>}
        </span>
        {detail && <span className="reel-mono text-[12.5px]">· {detail}</span>}
      </div>
      {activity.indexers === 0 && (
        <Problem>
          No indexers yet, so Reel has nowhere to look for releases. <SettingsLink section="indexers" label="Indexers" />
        </Problem>
      )}
      {activity.failing_indexers.map((ix) => (
        <Problem key={ix.id}>
          {ix.name} is failing{ix.last_error ? `: ${ix.last_error}` : '.'} <SettingsLink section="indexers" label="Indexers" />
        </Problem>
      ))}
      {pollError && <Problem>{pollError} This is what Reel said last.</Problem>}
    </section>
  );
}
