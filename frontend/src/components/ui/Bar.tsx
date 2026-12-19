/**
 * @file Bar.tsx
 * @description The page frame every section uses, on Frameer's shell parts. Desktop: the DockedBar over the stage
 * (the breadcrumb as a PillHeader: the parent, then the page with its count; the page's tools in BarTools), the
 * content scrolling under it, and the StageStatus line at the foot. While the section's pane docks beside the stage,
 * its heading row names the section in line with the bar, so a parent that is that section (Settings, Discover) is
 * left out of the breadcrumb; it comes back while the pane floats or is collapsed. Phone: the PhoneHeader (the mark,
 * or a Back chevron on a page with a parent; the title always shown in the bar; the page's actions; Search and Settings as flat icons, at most three
 * with the actions; Search opens the palette) with the large title that collapses as the page scrolls.
 * Used by: every route under _app.
 */
import type { ReactNode } from 'react';
import { Link, useRouter, useRouterState } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';
import { BarTools, DockedBar, PhoneHeader, PhoneTool, PillHeader, STAGE_SCROLL, StageStatus, stageScroll, useIsMobile, type Crumb } from '@frameer/shell';
import { ReelMark } from '@/components/brand/ReelMark';
import { useDockedSection } from '@/components/shell/dockedSection';
import { openSearch } from '@/components/search/searchStore';

export interface PageParent {
  label: string;
  href: string;
}

interface PageProps {
  title: string;
  /** The crumb before the page (Series before a series, Settings before a section); on a phone, Back goes there. Left out of the desktop breadcrumb while it is the section whose pane docks. */
  parent?: PageParent;
  /** Beside the title in the crumb ("12 titles"). */
  count?: ReactNode;
  /** The page's tools: in the bar on the desktop, beside the title on a phone. */
  actions?: ReactNode;
  /** The status line at the foot of the stage (desktop): its parts, and one quiet note at the right. */
  status?: ReactNode[];
  statusRight?: ReactNode;
  children: ReactNode;
  /** Content without the standard padding (title pages with a hero, Settings' column). */
  bleed?: boolean;
}

function PhonePageHeader({ title, parent, actions }: Pick<PageProps, 'title' | 'parent' | 'actions'>) {
  const router = useRouter();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const inSettings = path.startsWith('/settings');
  const back = parent
    ? {
        label: `Back to ${parent.label}`,
        onClick: () => (router.history.canGoBack() ? router.history.back() : void router.navigate({ to: parent.href })),
      }
    : undefined;
  return (
    <PhoneHeader
      title={title}
      scrollKey={path}
      scrollers=".reel-scroll"
      leading={
        <Link to="/" aria-label="Reel, go to Tonight" className="flex flex-none rounded-[var(--radius-thumb)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:outline-none">
          <ReelMark size={30} />
        </Link>
      }
      back={back}
      actions={actions ? <div className="flex items-center gap-1">{actions}</div> : undefined}
      // The tab bar has no room for Settings; the phone reaches it from every page's header.
      tools={
        <>
          <PhoneTool label="Search" onClick={() => openSearch()}>
            <LineIcon name="search" size={18} inherit />
          </PhoneTool>
          {!inSettings && (
            <PhoneTool label="Settings" href="/settings">
              <LineIcon name="settings" size={18} inherit />
            </PhoneTool>
          )}
        </>
      }
    />
  );
}

export function Page({ title, parent, count, actions, status, statusRight, children, bleed }: PageProps) {
  const phone = useIsMobile();
  const docked = useDockedSection();
  // The docked pane's heading already names the section the parent would.
  const crumbParent = parent && parent.href !== docked ? parent : undefined;
  const crumbs: Crumb[] = [...(crumbParent ? [{ key: 'parent', label: crumbParent.label, href: crumbParent.href }] : []), { key: 'page', label: title, count, current: true }];
  const body = bleed ? children : <div className="reel-page">{children}</div>;
  if (phone) {
    return (
      <>
        <PhonePageHeader title={title} parent={parent} actions={actions} />
        <div className="reel-scroll" data-scroll-restoration-id="stage">
          {body}
        </div>
      </>
    );
  }
  return (
    <>
      <div {...stageScroll} className={`reel-scroll ${STAGE_SCROLL}`} data-scroll-restoration-id="stage">
        {body}
      </div>
      <StageStatus parts={status ?? []} trailing={statusRight} />
      <DockedBar crumbs={<PillHeader crumbs={crumbs} bar />} trailing={actions ? <BarTools divider={false} trailing={actions} /> : null} />
    </>
  );
}

/** A titled row (shelf) with an optional line on the right. */
export function Row({ title, note, children }: { title: ReactNode; note?: ReactNode; children: ReactNode }) {
  return (
    <section>
      <div className="reel-row-head">
        <h2>{title}</h2>
        {note && <p>{note}</p>}
      </div>
      {children}
    </section>
  );
}
