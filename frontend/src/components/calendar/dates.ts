/**
 * @file dates.ts
 * @description Calendar arithmetic on plain local days ("2026-11-14"), the form the API writes air and release dates
 * in. Days are built at local noon so a daylight saving change never moves one to the day before; weeks start on
 * Monday, as they do in the Netherlands.
 * Used by: CalendarScreen, Agenda, DayGrid.
 */

/** A Date's local day. */
export function isoDay(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** A local day as a Date at noon. */
export function parseDay(s: string): Date {
  const [y, m, d] = s.slice(0, 10).split('-').map(Number);
  return new Date(y ?? 1970, (m ?? 1) - 1, d ?? 1, 12);
}

export function addDays(s: string, n: number): string {
  const d = parseDay(s);
  d.setDate(d.getDate() + n);
  return isoDay(d);
}

/** The Monday of the week a day falls in. */
export function mondayOf(s: string): string {
  const d = parseDay(s);
  return addDays(s, -((d.getDay() + 6) % 7));
}

/** The days from `from`, `count` of them. */
export function daysFrom(from: string, count: number): string[] {
  return Array.from({ length: count }, (_, i) => addDays(from, i));
}

/** "Today", "Tomorrow", else the weekday and date ("Wednesday 19 Nov", with the year when not this year). */
export function agendaHeading(s: string, today: string): string {
  if (s === today) return 'Today';
  if (s === addDays(today, 1)) return 'Tomorrow';
  if (s === addDays(today, -1)) return 'Yesterday';
  const d = parseDay(s);
  const opts: Intl.DateTimeFormatOptions = { weekday: 'long', day: 'numeric', month: 'short' };
  if (d.getFullYear() !== parseDay(today).getFullYear()) opts.year = 'numeric';
  return d.toLocaleDateString('en-GB', opts);
}

/** The whole date for a screen reader ("Wednesday 19 November 2026"). */
export function spokenDay(s: string): string {
  return parseDay(s).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
}

/** "16 Nov – 20 Dec 2026"; the year on both ends when they differ. */
export function rangeLabel(from: string, to: string): string {
  const a = parseDay(from);
  const b = parseDay(to);
  const same = a.getFullYear() === b.getFullYear();
  const left = a.toLocaleDateString('en-GB', same ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' });
  const right = b.toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
  return `${left} – ${right}`;
}

/** Short weekday names, Monday first. */
export const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
