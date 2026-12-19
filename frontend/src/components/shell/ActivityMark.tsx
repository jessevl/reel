/**
 * @file ActivityMark.tsx
 * @description The Activity button in the rail with what is happening drawn on it: a coral ring for the average
 * progress of downloads and a count of things that need someone. The words go into the button's label for screen
 * readers (via a visually hidden note next to it); the ring and count are decoration.
 * Used by: AppShell (Rail renderSection).
 */
import type { ReactNode } from 'react';
import type { ActivitySummary } from '@/stores/activitySummary';

const R = 20;
const C = 2 * Math.PI * R;

export function ActivityMark({ summary, children }: { summary: ActivitySummary; children: ReactNode }) {
  const { progress, needsYou } = summary;
  const words = [progress !== null ? `downloads ${Math.round(progress * 100)} % done` : '', needsYou ? `${needsYou} need${needsYou === 1 ? 's' : ''} you` : ''].filter(Boolean).join(', ');
  return (
    <span className="reel-railmark">
      {children}
      {progress !== null && (
        <svg className="reel-railmark-ring" viewBox="0 0 46 46" aria-hidden="true">
          <circle cx="23" cy="23" r={R} className="track" />
          <circle cx="23" cy="23" r={R} className="done" strokeDasharray={`${(progress * C).toFixed(1)} ${C.toFixed(1)}`} />
        </svg>
      )}
      {needsYou > 0 && (
        <span className="reel-railmark-count" aria-hidden="true">
          {needsYou > 9 ? '9+' : needsYou}
        </span>
      )}
      {words && <span className="sr-only">{words}</span>}
    </span>
  );
}
