/**
 * @file Empty.tsx
 * @description An empty or error state: a clay picture (or a line icon), a heading, one sentence and at most one action;
 * and Loading, which waits 300 ms before showing anything and then shows a skeleton of what is coming.
 * Used by: every list that can be empty.
 */
import type { ReactNode } from 'react';
import { Skeleton, type SkeletonShape } from './Skeleton';
import { useAfter } from './useAfter';
import { LineIcon, type LineName } from '@frameer/icons';
import { EmptyPicture, type EmptyScene } from '@/components/pictures/LazyPictures';

export function Empty({ icon = 'film', picture, title, children, action }: { icon?: LineName; picture?: EmptyScene; title: string; children?: ReactNode; action?: ReactNode }) {
  return (
    <div className="reel-empty">
      {picture ? <EmptyPicture scene={picture} className="mb-1 h-[130px] w-[200px]" /> : <LineIcon name={icon} size={36} />}
      <h2>{title}</h2>
      {children && <p className="max-w-[46ch] text-[14px]">{children}</p>}
      {action}
    </div>
  );
}

/**
 * Loading without a flash: nothing for the first 300 ms (most answers come sooner), then a skeleton shaped like what is
 * coming (`shape`), with the words for screen readers; after 3 s a line says it is still loading.
 */
export function Loading({ label = 'Loading…', shape = 'text' }: { label?: string; shape?: SkeletonShape | 'text' }) {
  const shown = useAfter(300);
  const slow = useAfter(3000);
  if (!shown) return <div role="status" aria-busy="true" className="sr-only">{label}</div>;
  return (
    <div role="status" aria-busy="true" className="reel-loading">
      <span className="sr-only">{label}</span>
      {shape === 'text' ? <p className="reel-loading-text">{label}</p> : <Skeleton shape={shape} />}
      {slow && <p className="reel-loading-slow">Still loading…</p>}
    </div>
  );
}
