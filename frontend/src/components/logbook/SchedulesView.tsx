/**
 * @file SchedulesView.tsx
 * @description The Schedules tab: every background job in plain words, how often it runs (a short choice per job;
 * the safe minimums are the first choice, so indexers are never hammered), what its last run did, when the next one
 * is, and Run now (a job with one schedule shows it as text); a running job shows how far it is. On a phone each job is a block: name and line, then the
 * choice, then last and next, then the button.
 * Rules: a choice saves at once; Run now answers at once and the row turns to Running; the list is read every 3 s
 * while a job runs, every 20 s otherwise (a hidden tab skips its turn). A job's lines appear in Logs under Jobs.
 * Used by: LogsScreen.
 */
import { useCallback, useEffect, useId, useState } from 'react';
import { reelStatus } from '@/api/reel';
import { messageOf } from '@/api/client';
import type { JobStatus } from '@/api/types';
import { Empty, Loading } from '@/components/ui/Empty';
import { Btn } from '@/components/settings/kit';
import { dayTime, took, untilWords } from '@/components/health/words';
import { toast } from '@/stores/toast';
import type { StatusLine } from './LogsScreen';

function lastLine(j: JobStatus): string {
  if (!j.last) return 'Not run yet';
  const parts = [dayTime(j.last.started_at), took(j.last.duration_ms)];
  if (j.last.summary) parts.push(j.last.summary.replace(/\.$/, ''));
  return parts.join(' · ');
}

function JobRow({ j, onChange, onRun }: { j: JobStatus; onChange: (every: string) => void; onRun: () => void }) {
  const id = useId();
  const pct = j.progress && j.progress.total > 0 ? Math.min(100, Math.round((j.progress.done / j.progress.total) * 100)) : null;
  return (
    <li className="lg-job" data-running={j.running || undefined}>
      <div className="lg-job-what">
        <div className="lg-job-name" id={id}>
          {j.name}
        </div>
        <p>{j.description}</p>
        {j.running && j.progress ? (
          <div className="lg-job-progress">
            <div className="reel-st-meter" role="progressbar" aria-labelledby={id} aria-valuemin={0} aria-valuemax={j.progress.total} aria-valuenow={j.progress.done}>
              <i style={{ width: `${pct ?? 0}%` }} />
            </div>
            <span>
              {j.progress.done.toLocaleString('en-GB')} of {j.progress.total.toLocaleString('en-GB')}
            </span>
          </div>
        ) : null}
      </div>
      <div className="lg-job-every">
        {j.fixed ? (
          <span className="lg-fixed">{j.every_label}</span>
        ) : (
          <select className="reel-st-select" aria-label={`How often: ${j.name}`} value={j.every} onChange={(e) => onChange(e.target.value)}>
            {j.choices.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
          </select>
        )}
      </div>
      <div className="lg-job-last" data-failed={j.last?.failed || undefined}>
        <span className="lg-job-label">Last run</span>
        {j.running ? 'Running now' : lastLine(j)}
      </div>
      <div className="lg-job-next" data-late={j.late || undefined}>
        <span className="lg-job-label">Next</span>
        {j.running ? '' : j.late ? 'Late' : j.next_at ? untilWords(j.next_at) : ''}
      </div>
      <div className="lg-job-act">
        {j.running ? (
          <span className="lg-running">
            <span className="dot" aria-hidden="true" />
            Running
          </span>
        ) : (
          <Btn onClick={onRun} aria-label={`Run now: ${j.name}`}>
            Run now
          </Btn>
        )}
      </div>
    </li>
  );
}

export function SchedulesView({ onStatus }: { onStatus: (s: StatusLine) => void }) {
  const [jobs, setJobs] = useState<JobStatus[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    reelStatus.jobs().then(
      (r) => {
        setJobs(r.jobs);
        setError(null);
      },
      (err: unknown) => setError(messageOf(err)),
    );
  }, []);

  useEffect(load, [load]);

  const anyRunning = !!jobs?.some((j) => j.running);
  useEffect(() => {
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') load();
    }, anyRunning ? 3000 : 20_000);
    return () => window.clearInterval(id);
  }, [anyRunning, load]);

  useEffect(() => {
    if (!jobs) return;
    const running = jobs.filter((j) => j.running).length;
    onStatus({ parts: [`${jobs.length} jobs${running ? ` · ${running} running` : ''}`], right: 'Times are local' });
  }, [jobs, onStatus]);

  const replace = (next: JobStatus) => setJobs((cur) => (cur ?? []).map((j) => (j.id === next.id ? next : j)));

  const change = async (j: JobStatus, every: string) => {
    try {
      replace(await reelStatus.setJobEvery(j.id, every));
      toast(`${j.name}: ${j.choices.find((c) => c.id === every)?.label.toLowerCase() ?? 'saved'}.`);
    } catch (err) {
      toast.error(messageOf(err));
      load();
    }
  };

  const run = async (j: JobStatus) => {
    replace({ ...j, running: true, progress: undefined });
    try {
      await reelStatus.runJob(j.id);
      // The job starts in the background: read again shortly for its state.
      window.setTimeout(load, 600);
    } catch (err) {
      toast.error(messageOf(err));
      load();
    }
  };

  if (!jobs) {
    return error ? (
      <Empty picture="error" icon="warning" title="The jobs did not load">
        {error}
      </Empty>
    ) : (
      <Loading label="Reading the jobs…" />
    );
  }
  return (
    <div className="lg-view">
      <div className="lg-table lg-jobs">
        <div className="lg-cols lg-job-cols" aria-hidden="true">
          <span>Job</span>
          <span>How often</span>
          <span>Last run</span>
          <span>Next</span>
          <span />
        </div>
        <ul aria-label="Background jobs">
          {jobs.map((j) => (
            <JobRow key={j.id} j={j} onChange={(every) => void change(j, every)} onRun={() => void run(j)} />
          ))}
        </ul>
      </div>
      <p className="lg-foot">Each job's lines appear in Logs under Jobs. Times are local.</p>
    </div>
  );
}
