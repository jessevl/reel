/**
 * @file words.ts
 * @description How the status pages say times: "just now", "2 minutes ago", "in 9 min", "14:02", "Today 04:00",
 * "3.1 s".
 * Used by: HealthScreen, components/logbook (the log and the schedules).
 */

/** "just now", "a minute ago", "2 minutes ago", "an hour ago", "3 hours ago". */
export function sinceWords(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const mins = Math.floor((now - t) / 60000);
  if (mins < 1) return 'just now';
  if (mins === 1) return 'a minute ago';
  if (mins < 60) return `${mins} minutes ago`;
  const h = Math.floor(mins / 60);
  return h === 1 ? 'an hour ago' : `${h} hours ago`;
}

/** "in a moment", "in 9 min", "in 2 h", or the time ("tomorrow 03:00") when it is more than 12 hours away. */
export function untilWords(iso: string, now = Date.now()): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return '';
  const mins = Math.round((t - now) / 60000);
  if (mins < 1) return 'in a moment';
  if (mins < 60) return `in ${mins} min`;
  if (mins < 12 * 60) return `in ${Math.round(mins / 60)} h`;
  return dayTime(iso, now).toLowerCase();
}

/** "14:02" today, "Yesterday 04:00", "Tomorrow 03:00", "Sun 05:00" within a week, else "12 Nov 05:00". */
export function dayTime(iso: string, now = Date.now()): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const time = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const days = Math.round((start(d) - start(new Date(now))) / 86_400_000);
  if (days === 0) return time;
  if (days === -1) return `Yesterday ${time}`;
  if (days === 1) return `Tomorrow ${time}`;
  if (Math.abs(days) < 7) return `${d.toLocaleDateString('en-GB', { weekday: 'short' })} ${time}`;
  return `${d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${time}`;
}

/** "212 ms", "3.1 s", "41 s", "6 min". */
export function took(ms: number): string {
  if (ms < 1000) return `${Math.max(0, Math.round(ms))} ms`;
  const s = ms / 1000;
  if (s < 10) return `${s.toFixed(1)} s`;
  if (s < 90) return `${Math.round(s)} s`;
  return `${Math.round(s / 60)} min`;
}
