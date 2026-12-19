/**
 * @file report.ts
 * @description The state of one problem report and its sending, shared by the player's sheet and a title page's
 * dialog: the kind, the detail, the note, "Then", the server's facts about the file (loaded for the file being
 * reported), and Send. Rules: picking a kind resets "Then" to that kind's default (kinds.ts); a report goes once (Send
 * waits); a refusal is toasted with the server's sentence. Also the toast after a report, and which episode a series'
 * report starts at.
 * Used by: ReportForm, ReportDialog, components/player/ReportSheet.
 */
import { useEffect, useState } from 'react';
import { reelProblems } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { EpisodeView, FileFacts, Problem, ProblemAction, ProblemKind, TitlePage } from '@/api/types';
import { watchOrder } from '@/components/title/playing';
import { toast } from '@/stores/toast';
import { defaultAction } from './kinds';

export interface ReportTarget {
  titleId: string;
  episodeId?: string;
  fileId: string;
  /** "Severance S2 E7", for the toast. */
  name: string;
}

export interface ReportSetup {
  target: ReportTarget;
  source: 'player' | 'title';
  /** What the player knew, read when the report is sent. */
  context?: () => Record<string, unknown>;
  /** A kind to start with (a decode error starts at Won’t play). */
  start?: { kind: ProblemKind; detail?: string };
  /** What the player saw, said under the server's facts ("The player stopped: …"). */
  seen?: string;
  /** How it played, after the release in the last line ("direct play"). */
  how?: string;
}

export interface Report {
  setup: ReportSetup;
  kind: ProblemKind | null;
  detail: string;
  note: string;
  action: ProblemAction;
  facts: FileFacts | null;
  busy: boolean;
  sent: Problem | null;
  canSend: boolean;
  pickKind: (kind: ProblemKind) => void;
  pickDetail: (detail: string) => void;
  setNote: (note: string) => void;
  setAction: (action: ProblemAction) => void;
  /** Sends the report; answers the problem, or null when the server refused (its sentence is toasted). */
  send: () => Promise<Problem | null>;
}

export function useReport(setup: ReportSetup): Report {
  const [kind, setKind] = useState<ProblemKind | null>(setup.start?.kind ?? null);
  const [detail, setDetail] = useState(setup.start?.detail ?? '');
  const [note, setNote] = useState('');
  const [action, setAction] = useState<ProblemAction>(defaultAction(setup.start?.kind ?? null));
  const [facts, setFacts] = useState<{ fileId: string; facts: FileFacts } | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState<Problem | null>(null);
  const fileId = setup.target.fileId;

  useEffect(() => {
    let alive = true;
    reelProblems
      .facts(fileId)
      .then((f) => alive && setFacts({ fileId, facts: f }))
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [fileId]);

  const pickKind = (k: ProblemKind) => {
    setKind(k);
    setDetail('');
    setAction(defaultAction(k));
  };

  const send = async () => {
    if (busy) return null;
    const k: ProblemKind = kind ?? 'other';
    setBusy(true);
    try {
      const p = await reelProblems.report({
        title_id: setup.target.titleId,
        episode_id: setup.target.episodeId,
        file_id: setup.target.fileId,
        kind: k,
        detail: detail || undefined,
        note: note.trim() || undefined,
        source: setup.source,
        action: k === 'subtitles' || action !== 'subtitles' ? action : 'tell',
        context: setup.context?.(),
      });
      setSent(p);
      return p;
    } catch (err) {
      toast.error(messageOf(err));
      return null;
    } finally {
      setBusy(false);
    }
  };

  return {
    setup,
    kind,
    detail,
    note,
    action,
    facts: facts && facts.fileId === fileId ? facts.facts : null,
    busy,
    sent,
    canSend: (kind !== null || note.trim() !== '') && !busy,
    pickKind,
    pickDetail: (d) => setDetail((cur) => (cur === d ? '' : d)),
    setNote,
    setAction,
    send,
  };
}

/** The toast after a report, by what happens next. */
export function sentMessage(p: Problem, name: string): string {
  if (p.state === 'replacing') return `Reel turned this release of ${name} down and is looking for another. The file stays until the new one is in.`;
  if (p.action === 'subtitles') return `Reported. Fix the subtitles of ${name} here, or later from Activity › Problems.`;
  return 'Reported. The household sees it in Activity › Problems.';
}

/** The episode a report starts at: the one asked for, else the last one watched (or started), else the first with a file. */
export function startEpisode(page: TitlePage, asked?: string): EpisodeView | null {
  const withFile = watchOrder(page).filter((e) => e.file_id);
  if (asked) {
    const e = withFile.find((x) => x.id === asked);
    if (e) return e;
  }
  const seen = [...withFile].reverse().find((e) => e.watched || e.position > 0);
  return seen ?? withFile[0] ?? null;
}

