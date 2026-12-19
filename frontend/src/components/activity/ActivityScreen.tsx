/**
 * @file ActivityScreen.tsx
 * @description Activity (/activity): what is on its way, what needs a person, what just finished, the history of the
 * library, the problems the household reported about files, and the blocklist. It is where someone looks when an episode has not shown up, so the top line says first
 * whether downloads can move at all (SABnzbd, failing indexers) and every problem links to where it is fixed.
 *
 * Layout: on the desktop the bar's segmented control switches Downloads (status, On its way, Needs you, Recent and the
 * History feed under it), Problems (with the open count) and Blocklist; on the phone one column with the segments
 * Downloads, Problems, History and Blocklist, because the feed under a long Recent list is out of reach of a thumb.
 * The segments are one list (TABS) with where each shows; `?tab=problems` opens on a segment.
 *
 * Rules: the data refreshes every 5 s while something downloads, 30 s otherwise, paused in a hidden tab (useActivity).
 * Actions act at once: the row leaves the list before the server answers, a toast says what happened, the screen
 * reloads; a refusal brings the row back with the server's sentence as an error toast. Removing a download has no
 * Undo (SABnzbd deletes the files), which is why it lives in the row's menu. A stalled download (no progress for 6
 * hours) offers "Try another release now" (remove and find another) and "Keep waiting" (its clock restarts) in the row;
 * a download waiting for free space sits under Needs you with "Try the import again".
 * Admins also see "Left in downloads" (LeftoverRows): files Reel could not place, kept on disk until matched by hand, retried or deleted.
 * The Subtitles segment (with its count) lists what lacks a wanted subtitle language (SubtitlesView); its Choose…
 * opens the subtitle chooser docked beside the page.
 * Used by: routes/_app.activity.
 */
import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Segmented, type SegmentedOption } from '@frameer/components';
import { useIsMobile } from '@frameer/shell';
import { reel, releaseSafety } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { Activity, GrabView, Leftover } from '@/api/types';
import { useIsAdmin } from '@/stores/auth';
import { Page, Row } from '@/components/ui/Bar';
import { Empty, Loading } from '@/components/ui/Empty';
import { bytes } from '@/lib/format';
import { toast } from '@/stores/toast';
import { BlocklistView } from './BlocklistView';
import { ActiveRow, NeedsRow, RecentRow, type GrabActions } from './GrabRows';
import { HistoryFeed } from './HistoryFeed';
import { LeftoverRow, type LeftoverActions } from './LeftoverRows';
import { deletedLine } from './leftovers';
import { StatusLine } from './StatusLine';
import { useActivity } from './useActivity';
import { grabName } from './words';
import { groupFailures } from './group';
import { ProblemsView } from '@/components/problems/ProblemsView';
import { SubtitlePanel, type SubtitleTarget } from '@/components/subtitles/SubtitlePanel';
import { SubtitlesView } from '@/components/subtitles/SubtitlesView';
import { useSubtitleCount } from '@/components/subtitles/useSubtitleCount';

type Tab = 'downloads' | 'problems' | 'subtitles' | 'history' | 'blocklist';

/** The segments in order, and where each shows. A new segment is one entry here and one branch of `body` below. */
const TABS: { id: Tab; label: string; desktop: boolean; phone: boolean }[] = [
  { id: 'downloads', label: 'Downloads', desktop: true, phone: true },
  { id: 'problems', label: 'Problems', desktop: true, phone: true },
  { id: 'subtitles', label: 'Subtitles', desktop: true, phone: true },
  { id: 'history', label: 'History', desktop: false, phone: true },
  { id: 'blocklist', label: 'Blocklist', desktop: true, phone: true },
];

function isTab(v: string | undefined): v is Tab {
  return TABS.some((t) => t.id === v);
}

/** The activity without one grab, wherever it is listed. */
function without(a: Activity, id: string): Activity {
  const keep = (g: GrabView) => g.id !== id;
  return { ...a, active: a.active.filter(keep), needs_you: a.needs_you.filter(keep), recent: a.recent.filter(keep) };
}

/** Left in downloads (admins): loaded with the screen and again after an action or when the list of recent grabs changes. */
function useLeftovers(admin: boolean, key: string) {
  const [list, setList] = useState<Leftover[]>([]);
  const load = useCallback(() => {
    if (!admin) return;
    reel.leftovers().then(
      (r) => setList(r.leftovers),
      () => undefined,
    );
  }, [admin]);
  useEffect(load, [load, key]);
  return { list, load, drop: (l: Leftover) => setList((cur) => cur.filter((x) => x !== l)) };
}

export function ActivityScreen({ tab: asked }: { tab?: string } = {}) {
  const phone = useIsMobile();
  const { data, error, refresh, patch } = useActivity();
  const [tab, setTab] = useState<Tab>(isTab(asked) ? asked : 'downloads');
  // The Problems segment reports its count as it loads, ahead of the next Activity poll.
  const [problemsSeen, setProblemsSeen] = useState<number | null>(null);
  const problemsOpen = problemsSeen ?? data?.problems_open ?? 0;
  // A segment without a place on this layout (the phone's History on the desktop) shows Downloads.
  const shown: Tab = TABS.some((t) => t.id === tab && (phone ? t.phone : t.desktop)) ? tab : 'downloads';
  // Subtitles: the open chooser (the row's key and its file) and a counter that reloads the list after a Use.
  const subtitleCount = useSubtitleCount();
  const [chooser, setChooser] = useState<{ key: string; target: SubtitleTarget } | null>(null);
  const [subsFresh, setSubsFresh] = useState(0);

  // One place for what follows an action: optimistic removal, the toast, the reload; a refusal reloads to undo it.
  const admin = useIsAdmin();
  const navigate = useNavigate();
  const left = useLeftovers(admin, data ? data.recent.map((g) => `${g.id}:${g.state}`).join(',') : '');
  const leftoverActions: LeftoverActions = {
    matchByHand: (l) => void navigate({ to: '/settings/$section', params: { section: 'import-files' }, search: { path: l.path } }),
    retry: (l) => {
      if (!l.grab_id) return;
      void (async () => {
        try {
          await reel.retryGrab(l.grab_id as string);
          toast(`Trying the import of ${l.title || l.name} again.`);
        } catch (err) {
          toast.error(messageOf(err));
        } finally {
          left.load();
          refresh();
        }
      })();
    },
    remove: async (l) => {
      try {
        const r = await reel.deleteLeftover(l.grab_id ? { grab_id: l.grab_id } : { path: l.path });
        left.drop(l);
        toast(deletedLine(l, r.freed_bytes));
      } finally {
        left.load();
      }
    },
  };

  const act = async (g: GrabView, run: () => Promise<unknown>, done: string) => {
    patch((a) => without(a, g.id));
    try {
      await run();
      toast(done);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      refresh();
    }
  };

  const actions: GrabActions = {
    remove: (g, findAnother) =>
      void act(
        g,
        () => reel.removeGrab(g.id, findAnother),
        findAnother ? `Removed ${grabName(g)}. Looking for another release.` : `Removed ${grabName(g)}.`,
      ),
    retry: (g) =>
      void act(
        g,
        () => reel.retryGrab(g.id),
        g.needs_space ? `Trying the import of ${grabName(g)} again.` : `Looking for another release of ${grabName(g)}.`,
      ),
    keepWaiting: (g) => {
      void (async () => {
        patch((a) => ({ ...a, active: a.active.map((x) => (x.id === g.id ? { ...x, stalled_since: '' } : x)) }));
        try {
          await releaseSafety.keepWaiting(g.id);
          toast(`Waiting longer for ${grabName(g)}.`);
        } catch (err) {
          toast.error(messageOf(err));
        } finally {
          refresh();
        }
      })();
    },
    dismiss: (g, older = []) => {
      const all = [g, ...older];
      void (async () => {
        patch((a) => all.reduce((acc, x) => without(acc, x.id), a));
        try {
          await Promise.all(all.map((x) => reel.dismissGrab(x.id)));
          toast(`Dismissed ${grabName(g)}.`);
        } catch (err) {
          toast.error(messageOf(err));
        } finally {
          refresh();
        }
      })();
    },
  };

  const counts: Partial<Record<Tab, number>> = { problems: problemsOpen, subtitles: subtitleCount ?? 0 };
  const options: SegmentedOption<Tab>[] = TABS.filter((t) => (phone ? t.phone : t.desktop)).map((t) => ({
    id: t.id,
    label: counts[t.id] ? `${t.label} ${counts[t.id]}` : t.label,
  }));
  const tabs = <Segmented label="Show" options={options} value={shown} onChange={setTab} className="whitespace-nowrap" />;

  // The history feed asks for its newest page again when a grab finishes or leaves, not on every 5 s poll.
  const freshKey = data ? data.recent.map((g) => `${g.id}:${g.state}`).join(',') : '';
  const sab = data?.sabnzbd;
  const speed = sab?.ok && !sab.paused && sab.speed_bytes ? `SABnzbd ${bytes(sab.speed_bytes)}/s` : sab?.paused ? 'SABnzbd is paused' : '';

  let body;
  if (shown === 'blocklist') {
    body = <BlocklistView />;
  } else if (shown === 'problems') {
    body = <ProblemsView onCount={setProblemsSeen} />;
  } else if (shown === 'subtitles') {
    body = <SubtitlesView open={chooser?.key ?? null} onChoose={(key, target) => setChooser({ key, target })} fresh={subsFresh} />;
  } else if (!data) {
    body = error ? (
      <Empty picture="error" icon="warning" title="Activity did not load" action={<button type="button" className="font-medium text-[var(--coral-ink)]" onClick={refresh}>Try again</button>}>
        {error}
      </Empty>
    ) : (
      <Loading label="Loading activity…" shape="rows" />
    );
  } else if (shown === 'history') {
    body = <HistoryFeed freshKey={freshKey} />;
  } else {
    const nothing = data.active.length === 0 && data.needs_you.length === 0 && data.recent.length === 0 && left.list.length === 0;
    body = (
      <>
        <StatusLine activity={data} pollError={error} />
        {data.needs_you.length > 0 && (
          <Row title="Needs you" note="Reel tried and gave up; pick what happens next">
            <ul className="reel-list m-0 list-none p-0">
              {groupFailures(data.needs_you).map(([g, ...older]) => (
                <NeedsRow key={g.id} g={g} older={older} actions={actions} />
              ))}
            </ul>
          </Row>
        )}
        {left.list.length > 0 && (
          <Row title="Left in downloads" note="Files Reel could not place in the library; they stay here until you deal with them">
            <ul className="reel-list m-0 list-none p-0">
              {left.list.map((l) => (
                <LeftoverRow key={l.grab_id ?? l.path} l={l} actions={leftoverActions} />
              ))}
            </ul>
          </Row>
        )}
        {data.active.length > 0 && (
          <Row title="On its way" note={`${data.active.length} in SABnzbd or being imported`}>
            <ul className="reel-list m-0 list-none p-0">
              {data.active.map((g) => (
                <ActiveRow key={g.id} g={g} actions={actions} />
              ))}
            </ul>
          </Row>
        )}
        {nothing && (
          <Empty picture="downloads" icon="download" title="No downloads yet">
            When Reel grabs a release for something you follow, it shows here until it is in the library.
          </Empty>
        )}
        {data.recent.length > 0 && (
          <Row title="Recent" note="Finished, failed or removed">
            <ul className="reel-list m-0 list-none p-0">
              {data.recent.map((g) => (
                <RecentRow key={g.id} g={g} />
              ))}
            </ul>
          </Row>
        )}
        {!phone && (
          <Row title="History">
            <HistoryFeed freshKey={freshKey} />
          </Row>
        )}
      </>
    );
  }

  const subtitlePanel = (
    <SubtitlePanel
      target={shown === 'subtitles' ? (chooser?.target ?? null) : null}
      onClose={() => setChooser(null)}
      onUsed={() => setSubsFresh((n) => n + 1)}
      onLang={(lang) => setChooser((c) => (c ? { ...c, target: { ...c.target, lang } } : c))}
    />
  );

  // The subtitle chooser docks beside the page, as the release panel does on a title page.
  return (
    <div className="sb-split">
      <div className="sb-main">
        <Page
          title="Activity"
          count={
            shown === 'problems'
              ? problemsOpen > 0
                ? `${problemsOpen} ${problemsOpen === 1 ? 'problem' : 'problems'}`
                : undefined
              : data && data.active.length > 0
                ? `${data.active.length} on ${data.active.length === 1 ? 'its' : 'their'} way`
                : undefined
          }
          actions={phone ? undefined : tabs}
          status={[
            shown === 'problems'
              ? `${problemsOpen} open`
              : data
                ? `${data.needs_you.length} need${data.needs_you.length === 1 ? 's' : ''} you · ${data.recent.length} recent`
                : undefined,
          ]}
          statusRight={speed || undefined}
        >
          {phone && <div className="reel-chips reel-seg-scroll">{tabs}</div>}
          {body}
        </Page>
      </div>
      {subtitlePanel}
    </div>
  );
}
