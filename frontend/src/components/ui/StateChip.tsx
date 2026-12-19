/**
 * @file StateChip.tsx
 * @description The chip that says where a title or episode is: Available, Wanted, Downloading 41%, Coming, Not
 * followed, or a free label ("On Netflix", "In watchlist"). Colour comes from the state (reel.css).
 * Used by: posters, episode rows, Activity, the calendar.
 */
import type { State } from '@/api/types';
import { stateWord } from '@/lib/format';

interface StateChipProps {
  state?: State | 'failed' | 'muted';
  progress?: number;
  label?: string;
  plain?: boolean;
}

export function StateChip({ state = 'muted', progress, label, plain }: StateChipProps) {
  const text = label ?? (state === 'failed' ? 'Failed' : state === 'muted' ? '' : stateWord(state, progress));
  if (!text) return null;
  return (
    <span className={`reel-chip${plain ? ' plain' : ''}`} data-state={state}>
      {text}
    </span>
  );
}
