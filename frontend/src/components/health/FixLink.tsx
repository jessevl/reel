/**
 * @file FixLink.tsx
 * @description Where a health problem is fixed, as a link: a Settings section id becomes "Settings › Subtitles"
 * (`/settings/subtitles`), an app route ("/activity", "/settings/logs?tab=schedules") keeps the label the server gave
 * it. Routes come from the server as text, so the link pushes them through the router's history.
 * Used by: HealthScreen (each row). fixOf (fix.ts) gives the path and the words.
 */
import type { MouseEvent, ReactNode } from 'react';
import { useRouter } from '@tanstack/react-router';

export function FixLink({ href, className, children }: { href: string; className?: string; children: ReactNode }) {
  const router = useRouter();
  const go = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    router.history.push(href);
  };
  return (
    <a href={href} className={className} onClick={go}>
      {children}
    </a>
  );
}
