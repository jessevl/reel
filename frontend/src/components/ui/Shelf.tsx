/**
 * @file Shelf.tsx
 * @description One row of posters or wide cards that scrolls sideways inside itself. The row runs to the edges of the
 * page (its first item lines up with the page's text, the rest slide under the card's edge), snaps to items, hides its
 * scrollbar and fades the edge where more is waiting. On a pointer device, round arrow buttons appear over the ends
 * while the row is hovered or focused and move it by most of its width; a mouse can also drag it (a short drag still
 * clicks; a longer one scrolls and does not open what it started on). Touch scrolls it by hand.
 * Keyboard: the whole row is one Tab stop (the item last focused, else the first); the arrow keys, Home and End move
 * along it. Back to a page puts each row where it was (the router's scroll restoration, keyed by the row's label).
 * Used by: Tonight, Discover's shelves, a title's cast and similar titles, Preview, Needs a match.
 */
import { useEffect, useRef, type DragEvent, type FocusEvent, type KeyboardEvent, type PointerEvent, type ReactNode, type RefObject } from 'react';
import { LineIcon } from '@frameer/icons';
import { useHorizontalScrollArrows } from '@frameer/hooks/useHorizontalScrollArrows';

interface ShelfProps {
  children: ReactNode;
  /** `wide` for 16:9 cards, `small` for faces and stills; posters by default. */
  size?: 'poster' | 'wide' | 'small';
  /** Render the row as a list (`ul`); its children are then `li`. */
  list?: boolean;
  /** What the row holds, for assistive technology ("Cast", "Continue watching"); also keys its scroll position. */
  label?: string;
  className?: string;
}

const FOCUSABLE = 'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"]), [data-shelf-stop]';

/** The row's item (direct child) holding `node`. */
function itemOf(row: HTMLElement, node: EventTarget | null): Element | null {
  let el = node instanceof Element ? node : null;
  while (el && el.parentElement !== row) el = el.parentElement;
  return el;
}

/** The first focusable element of each item: the one stop per item. */
function stops(row: HTMLElement): HTMLElement[] {
  return [...row.children].map((item) => item.querySelector<HTMLElement>('a[href], button:not([disabled])')).filter((x): x is HTMLElement => !!x);
}

/** One Tab stop for the row: the current item's first control; every other control in the row leaves the Tab order. */
function useRovingRow(row: RefObject<HTMLElement | null>) {
  const current = useRef(0);
  useEffect(() => {
    const el = row.current;
    if (!el) return;
    const apply = () => {
      const all = stops(el);
      if (!all.length) return;
      current.current = Math.min(current.current, all.length - 1);
      el.querySelectorAll<HTMLElement>(FOCUSABLE).forEach((c) => {
        c.setAttribute('data-shelf-stop', '');
        c.tabIndex = -1;
      });
      all[current.current].tabIndex = 0;
    };
    apply();
    const watch = new MutationObserver(apply);
    watch.observe(el, { childList: true, subtree: true });
    return () => watch.disconnect();
  }, [row]);

  const onKeyDown = (e: KeyboardEvent<HTMLElement>) => {
    const el = row.current;
    if (!el || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key)) return;
    const all = stops(el);
    const item = itemOf(el, e.target);
    const from = all.findIndex((s) => itemOf(el, s) === item);
    const at = from < 0 ? current.current : from;
    const to = e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : Math.max(0, Math.min(all.length - 1, at + (e.key === 'ArrowRight' ? 1 : -1)));
    if (to === at && from >= 0) return;
    e.preventDefault();
    all[at].tabIndex = -1;
    all[to].tabIndex = 0;
    current.current = to;
    all[to].focus({ preventScroll: true });
    itemOf(el, all[to])?.scrollIntoView({ inline: 'nearest', block: 'nearest', behavior: 'smooth' });
  };
  // Clicking or tabbing into an item makes it the row's stop.
  const onFocus = (e: FocusEvent<HTMLElement>) => {
    const el = row.current;
    if (!el) return;
    const all = stops(el);
    const item = itemOf(el, e.target);
    const i = all.findIndex((s) => itemOf(el, s) === item);
    if (i < 0 || i === current.current) return;
    all[current.current]?.setAttribute('tabindex', '-1');
    all[i].tabIndex = 0;
    current.current = i;
  };
  return { onKeyDown, onFocus };
}

/** A mouse drags the row; past 6 px it is a drag, and the click that ends it is swallowed. */
function useDragScroll(scroller: RefObject<HTMLDivElement | null>) {
  const drag = useRef<{ x: number; left: number; moved: boolean; id: number } | null>(null);
  const onPointerDown = (e: PointerEvent<HTMLDivElement>) => {
    if (e.pointerType !== 'mouse' || e.button !== 0 || !scroller.current) return;
    drag.current = { x: e.clientX, left: scroller.current.scrollLeft, moved: false, id: e.pointerId };
  };
  const onPointerMove = (e: PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    const el = scroller.current;
    if (!d || !el) return;
    const dx = e.clientX - d.x;
    if (!d.moved && Math.abs(dx) < 6) return;
    if (!d.moved) {
      d.moved = true;
      el.setPointerCapture(d.id);
      el.classList.add('dragging');
    }
    el.scrollTo({ left: d.left - dx });
  };
  const end = () => {
    const el = scroller.current;
    if (drag.current?.moved && el) {
      el.classList.remove('dragging');
      // Let the snap settle on the nearest item, and swallow the click this drag would end with.
      const swallow = (ev: MouseEvent) => {
        ev.preventDefault();
        ev.stopPropagation();
      };
      el.addEventListener('click', swallow, { capture: true, once: true });
      window.setTimeout(() => el.removeEventListener('click', swallow, { capture: true }), 0);
    }
    drag.current = null;
  };
  // A link or picture would start the browser's own drag and steal the pointer.
  const onDragStart = (e: DragEvent<HTMLDivElement>) => e.preventDefault();
  return { onPointerDown, onPointerMove, onPointerUp: end, onPointerCancel: end, onDragStart };
}

export function Shelf({ children, size = 'poster', list, label, className }: ShelfProps) {
  const ref = useRef<HTMLDivElement | null>(null);
  const rowRef = useRef<HTMLElement | null>(null);
  const { canScrollLeft, canScrollRight, handleScrollBy } = useHorizontalScrollArrows(ref);
  const roving = useRovingRow(rowRef);
  const dragging = useDragScroll(ref);
  const Row = list ? 'ul' : 'div';
  return (
    <div className="reel-shelf-wrap" data-left={canScrollLeft || undefined} data-right={canScrollRight || undefined}>
      <div ref={ref} className="reel-shelf-scroll" data-scroll-restoration-id={label ? `shelf-${label}` : undefined} {...dragging}>
        <Row
          ref={(el: HTMLElement | null) => {
            rowRef.current = el;
          }}
          className={`reel-shelf ${size === 'poster' ? '' : size} ${className ?? ''}`}
          aria-label={label}
          onKeyDown={roving.onKeyDown}
          onFocus={roving.onFocus}
        >
          {children}
        </Row>
      </div>
      <button type="button" tabIndex={-1} aria-hidden="true" className="reel-shelf-arrow left" onClick={() => handleScrollBy('left')} disabled={!canScrollLeft}>
        <LineIcon name="chevronleft" size={18} inherit />
      </button>
      <button type="button" tabIndex={-1} aria-hidden="true" className="reel-shelf-arrow right" onClick={() => handleScrollBy('right')} disabled={!canScrollRight}>
        <LineIcon name="chevronright" size={18} inherit />
      </button>
    </div>
  );
}
