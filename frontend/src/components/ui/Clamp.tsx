/**
 * @file Clamp.tsx
 * @description A paragraph cut to a few lines with a More button when it runs longer (a title's overview); More shows
 * all of it and turns into Less. Short text shows no button.
 * Used by: TitleScreen (overview), OutsideTitle (overview).
 */
import { useLayoutEffect, useRef, useState } from 'react';

export function Clamp({ text, lines = 5, className }: { text: string; lines?: number; className?: string }) {
  const ref = useRef<HTMLParagraphElement | null>(null);
  const [open, setOpen] = useState(false);
  const [long, setLong] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || open) return;
    const check = () => setLong(el.scrollHeight > el.clientHeight + 2);
    check();
    const sizes = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(check) : null;
    sizes?.observe(el);
    return () => sizes?.disconnect();
  }, [text, open]);
  return (
    <div className="reel-clamp">
      <p ref={ref} className={className} style={open ? undefined : { WebkitLineClamp: lines, lineClamp: lines, display: '-webkit-box', WebkitBoxOrient: 'vertical', overflow: 'hidden' }}>
        {text}
      </p>
      {(long || open) && (
        <button type="button" className="reel-clamp-more" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? 'Less' : 'More'}
        </button>
      )}
    </div>
  );
}
