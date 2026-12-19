/**
 * @file useHoverCard.tsx
 * @description The card a Discover poster grows into on a desktop with a mouse: after 400 ms of hovering (the pointer
 * moved onto it; a page scrolling under a resting pointer does not count), or at once when the poster is reached
 * with the keyboard. It lies over the page (a portal to the body, so no shelf clips it), about 414 px wide: the
 * backdrop with the title, Add and follow (or the library state), the watchlist, the poster's … menu and Details;
 * the facts line (with IMDb's rating when Reel already has it, never spending an OMDb call); the reason and the
 * service that carries it. A Trailer button plays the trailer inside the card, only when pressed. Escape, leaving the
 * poster and card, or any scroll closes it. Touch screens keep the … menu and the long press.
 * Adapted from HolyArrs (AGPL-3.0), app/frontend/src/lib/ui/GrowCard.svelte (the timing and placement; no autoplay).
 * Used by: DiscoverPoster.
 */
import { useCallback, useEffect, useRef, useState, type FocusEvent, type PointerEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import type { DiscoverItem } from '@/api/types';
import { GrowCard } from './GrowCard';
import { canGrow, GROW_DELAY, placeCard } from './grow';
import type { ItemView } from './itemStore';

const PANEL = 124;

// The pointer's last position anywhere: a pointermove at the same spot is the page scrolling under a resting pointer.
let lastX = -1;
let lastY = -1;
if (typeof window !== 'undefined') {
  window.addEventListener(
    'pointermove',
    (e) => {
      lastX = e.clientX;
      lastY = e.clientY;
    },
    { passive: true },
  );
}

interface Bind {
  onPointerMove: (e: PointerEvent<HTMLElement>) => void;
  onPointerLeave: () => void;
  onFocus: (e: FocusEvent<HTMLElement>) => void;
  onBlur: (e: FocusEvent<HTMLElement>) => void;
}

/** Hover-card behaviour for one poster: spread `bind` on the poster's box, render `card`. */
export function useHoverCard(item: DiscoverItem, view: ItemView, enabled: boolean, openMenu: (at: HTMLElement) => void): { bind: Bind | undefined; card: ReactNode } {
  const [can] = useState(() => enabled && canGrow());
  const [at, setAt] = useState<DOMRect | null>(null);
  const anchor = useRef<HTMLElement | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const closing = useRef<number | undefined>(undefined);
  const inCard = useRef(false);

  const close = useCallback(() => {
    window.clearTimeout(timer.current);
    window.clearTimeout(closing.current);
    timer.current = undefined;
    inCard.current = false;
    setAt(null);
  }, []);
  const show = useCallback(() => {
    const pic = anchor.current?.querySelector('.reel-pic') ?? anchor.current;
    if (pic) setAt(pic.getBoundingClientRect());
  }, []);
  const later = useCallback(() => {
    window.clearTimeout(closing.current);
    closing.current = window.setTimeout(() => {
      if (!inCard.current) close();
    }, 140);
  }, [close]);

  useEffect(() => {
    if (!at) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') close();
    };
    window.addEventListener('scroll', close, { passive: true, capture: true });
    window.addEventListener('resize', close);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('scroll', close, { capture: true });
      window.removeEventListener('resize', close);
      window.removeEventListener('keydown', onKey);
    };
  }, [at, close]);
  useEffect(() => () => {
    window.clearTimeout(timer.current);
    window.clearTimeout(closing.current);
  }, []);

  if (!can) return { bind: undefined, card: null };
  const bind: Bind = {
    onPointerMove: (e) => {
      if (e.pointerType !== 'mouse' || at || timer.current !== undefined) return;
      if (e.clientX === lastX && e.clientY === lastY) return;
      anchor.current = e.currentTarget;
      window.clearTimeout(closing.current);
      timer.current = window.setTimeout(() => {
        timer.current = undefined;
        show();
      }, GROW_DELAY);
    },
    onPointerLeave: () => {
      window.clearTimeout(timer.current);
      timer.current = undefined;
      if (at) later();
    },
    onFocus: (e) => {
      anchor.current = e.currentTarget;
      if (!at && (e.target as HTMLElement).matches?.(':focus-visible')) show();
    },
    onBlur: (e) => {
      const next = e.relatedTarget as Node | null;
      if (next && e.currentTarget.contains(next)) return;
      if (at && !inCard.current) close();
    },
  };
  const card =
    at &&
    createPortal(
      <GrowCard
        item={item}
        view={view}
        place={placeCard({ left: at.left, top: at.top, width: at.width, height: at.height }, PANEL, { width: window.innerWidth, height: window.innerHeight })}
        onEnter={() => {
          inCard.current = true;
          window.clearTimeout(closing.current);
        }}
        onLeave={() => {
          inCard.current = false;
          later();
        }}
        onMore={(el) => openMenu(el)}
        onClose={close}
      />,
      document.body,
    );
  return { bind, card };
}
