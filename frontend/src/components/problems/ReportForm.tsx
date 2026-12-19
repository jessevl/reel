/**
 * @file ReportForm.tsx
 * @description "What is wrong?": the report form the player's sheet and a title page's dialog share. Four kinds as
 * cards (Picture, Sound, Subtitles, Won’t play), then the kind's short list as chips, the note of what Reel already
 * knows (the server's facts about the file's audio, plus what the player saw), an optional text box (with no kind
 * picked, the text alone is an "Other" report), and "Then": turn this release down and find another, fix the
 * subtitles, or only tell the household. Rules: picking a kind resets "Then" to that kind's default (kinds.ts); a
 * report is sent once (Send waits); after a subtitles report the form shows the way into the subtitle tools instead
 * of closing. The containers (sheet, dialog) own the header and decide where the buttons sit.
 * The state and the sending live in report.ts (useReport).
 * Used by: components/player/ReportSheet, ReportDialog.
 */
import clsx from 'clsx';
import { LineIcon } from '@frameer/icons';
import type { FileFacts, Problem, ProblemAction } from '@/api/types';
import { ACTIONS, KINDS, chooseSubtitleHref, timingHref } from './kinds';
import type { Report } from './report';
import './problems.css';

/** The server's sentence with its fact in bold ("This file has **Italian audio only**; …"). */
function FactSentence({ facts }: { facts: FileFacts }) {
  const key = facts.short.replace(/\.$/, '');
  const at = key ? facts.sentence.indexOf(key) : -1;
  if (at < 0) return <>{facts.sentence}</>;
  return (
    <>
      {facts.sentence.slice(0, at)}
      <b>{key}</b>
      {facts.sentence.slice(at + key.length)}
    </>
  );
}

export function ReportFields({ r, compact = false }: { r: Report; compact?: boolean }) {
  const def = KINDS.find((k) => k.id === r.kind);
  const facts = r.facts;
  const knew = r.setup.source === 'player' ? 'Reel adds what the player saw to the report.' : 'Reel adds what it knows about the file to the report.';
  const actions: ProblemAction[] = r.kind === 'subtitles' ? ['subtitles', 'replace', 'tell'] : ['replace', 'tell'];
  const release = facts?.release ?? '';
  return (
    <div className={clsx('pr-form', compact && 'compact')}>
      <div className="pr-kinds" role="group" aria-label="What is wrong">
        {KINDS.map((k) => (
          <button key={k.id} type="button" className="pr-kind" aria-pressed={r.kind === k.id} onClick={() => r.pickKind(k.id)}>
            <LineIcon name={k.icon} size={compact ? 19 : 20} inherit />
            <span>
              <b>{k.label}</b>
              {!compact && <small>{k.hint}</small>}
            </span>
          </button>
        ))}
      </div>

      {def && (
        <div className="pr-group">
          {!compact && <div className="pr-label">{def.label}</div>}
          <div className="pr-chips" role="group" aria-label={`${def.label}: what exactly`}>
            {def.details.map((d) => (
              <button key={d.id} type="button" className="pr-chip" aria-pressed={r.detail === d.id} onClick={() => r.pickDetail(d.id)}>
                {d.label}
              </button>
            ))}
          </div>
        </div>
      )}

      {(facts?.sentence || r.setup.seen) && (
        <div className="pr-knew" role="note">
          <LineIcon name={r.setup.seen ? 'warning' : 'sound'} size={16} inherit />
          <p>
            {facts?.sentence && <FactSentence facts={facts} />}
            {facts?.sentence && r.setup.seen ? ' ' : ''}
            {r.setup.seen}
            {!compact && <> {knew}</>}
          </p>
        </div>
      )}

      <label className="pr-group">
        <span className="pr-label">{r.kind ? 'Anything else (optional)' : 'Something else? Say what'}</span>
        <textarea
          className="pr-note"
          rows={compact ? 2 : 3}
          maxLength={500}
          placeholder="e.g. it starts at 12 minutes"
          value={r.note}
          onChange={(e) => r.setNote(e.currentTarget.value)}
        />
      </label>

      <fieldset className="pr-group pr-then">
        <legend className="pr-label">Then</legend>
        {actions.map((a) => (
          <label key={a} className="pr-radio">
            <input type="radio" name="pr-then" value={a} checked={r.action === a} onChange={() => r.setAction(a)} />
            <span>
              <span>{ACTIONS[a].label}</span>
              {!compact && <small>{ACTIONS[a].sub}</small>}
            </span>
          </label>
        ))}
      </fieldset>

      {!compact && release && (
        <p className="pr-release reel-mono">
          {release}
          {r.setup.how ? ` · ${r.setup.how}` : ''}
        </p>
      )}
    </div>
  );
}

/** After a subtitles report: the way into the subtitle tools (stream D's: the player's timing popover, the title
 * page's subtitle chooser). `go` follows an address inside the app. */
export function SubtitleNext({ problem, go }: { problem: Problem; go: (href: string) => void }) {
  return (
    <div className="pr-next">
      <LineIcon name="checkcircle" size={28} inherit />
      <p>
        <b>Reported.</b> Fix it now, or later from Activity › Problems. The problem closes once a fix is saved.
      </p>
      <div className="pr-next-acts">
        <button type="button" className="pr-btn primary" onClick={() => go(timingHref(problem.file_id, problem.episode_id || undefined))}>
          <LineIcon name="captions" size={16} inherit />
          Fix the timing…
        </button>
        <button type="button" className="pr-btn" onClick={() => go(chooseSubtitleHref(problem.title_id, problem.file_id))}>
          Choose another subtitle…
        </button>
      </div>
    </div>
  );
}
