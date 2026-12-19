/**
 * @file DayGrid.tsx
 * @description The calendar as a grid on the desktop: seven columns, Monday first, one row per week (one for Week,
 * five for Month). Each day lists its items as compact chips (a small poster without colour, the title and episode
 * code, a state dot) that link to the title page; Week has room for the episode name too.
 *
 * Rules: posters are drawn in greys here because thirty coloured posters in a grid compete with each other and with
 * the one coral ring that marks today. Days before today are dimmed. Every chip's accessible name and tooltip is the
 * full sentence (title, episode, state), since the visible text is cut short. Each day is a list under a heading the
 * screen reader hears as the whole date; the weekday row above is decoration.
 * Used by: CalendarScreen (Week and Month on the desktop).
 */
import type { CalendarItem } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { daysFrom, parseDay, spokenDay, WEEKDAYS } from './dates';
import { itemKey, itemLine, itemSentence, stateDot } from './itemWords';
import { TitleLink } from '@/components/title/links';

interface DayGridProps {
  from: string;
  weeks: number;
  items: CalendarItem[];
  today: string;
}

function Chip({ it }: { it: CalendarItem }) {
  const short = it.kind === 'film' ? (it.release === 'cinema' ? 'cinema' : 'digital') : it.code;
  return (
    <TitleLink
      kind={it.kind === 'film' ? 'film' : 'series'}
      tmdbId={it.tmdb_id}
      id={it.title_id}
      title={itemSentence(it)}
      aria-label={itemSentence(it)}
      className="flex min-w-0 items-center gap-1.5 rounded-[7px] bg-[var(--paper-2)] py-0.5 pl-0.5 pr-1.5 text-[11.5px] leading-tight text-[var(--ink)] hover:bg-[var(--hover)]"
    >
      <span className="w-[14px] flex-none">
        <Picture path={it.poster} size="w92" alt="" fallback="" className="grayscale rounded-[3px]!" />
      </span>
      <span className="min-w-0 flex-1 truncate">
        {it.title}
        {short && <span className="text-[var(--ink-2)]"> {short}</span>}
      </span>
      <span aria-hidden="true" className="h-1.5 w-1.5 flex-none rounded-full" style={{ background: stateDot(it.state) }} />
    </TitleLink>
  );
}

function Card({ it }: { it: CalendarItem }) {
  return (
    <TitleLink
      kind={it.kind === 'film' ? 'film' : 'series'}
      tmdbId={it.tmdb_id}
      id={it.title_id}
      title={itemSentence(it)}
      className="flex min-w-0 gap-2 rounded-[10px] bg-[var(--paper-2)] p-1.5 hover:bg-[var(--hover)]"
    >
      <span className="w-[30px] flex-none">
        <Picture path={it.poster} size="w92" alt="" fallback="" className="grayscale" />
      </span>
      <span className="grid min-w-0 flex-1 content-start gap-0.5">
        <span className="truncate text-[12.5px] font-[560] text-[var(--ink)]">{it.title}</span>
        <span className="line-clamp-2 text-[11.5px] text-[var(--ink-2)]">{itemLine(it)}</span>
        <StateChip state={it.state} />
      </span>
    </TitleLink>
  );
}

export function DayGrid({ from, weeks, items, today }: DayGridProps) {
  const byDay = new Map<string, CalendarItem[]>();
  for (const it of items) {
    const key = it.date.slice(0, 10);
    const list = byDay.get(key);
    if (list) list.push(it);
    else byDay.set(key, [it]);
  }
  const days = daysFrom(from, weeks * 7);
  const tall = weeks === 1;

  return (
    <div className="overflow-hidden rounded-[var(--radius-list,18px)] border border-[var(--line)]">
      <div aria-hidden="true" className="grid grid-cols-7 border-b border-[var(--line)] bg-[var(--paper-2)]">
        {WEEKDAYS.map((w) => (
          <div key={w} className="px-2 py-1.5 text-[11.5px] font-semibold text-[var(--ink-2)]">
            {w}
          </div>
        ))}
      </div>
      <ol className="m-0 grid list-none grid-cols-7 p-0">
        {days.map((d, i) => {
          const date = parseDay(d);
          const isToday = d === today;
          const past = d < today;
          const list = byDay.get(d) ?? [];
          // The month's name where it changes (and on the first cell) so a five-week grid reads without a legend.
          const label = i === 0 || date.getDate() === 1 ? date.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }) : String(date.getDate());
          return (
            <li
              key={d}
              aria-current={isToday ? 'date' : undefined}
              className={`relative grid min-w-0 content-start gap-1 p-1.5 ${tall ? 'min-h-[300px]' : 'min-h-[104px]'} ${i % 7 ? 'border-l border-[var(--line)]' : ''} ${i >= 7 ? 'border-t border-[var(--line)]' : ''}`}
              style={isToday ? { boxShadow: 'inset 0 0 0 2px var(--coral-line)' } : undefined}
            >
              <h3 className={`m-0 flex ${past ? 'opacity-60' : ''}`}>
                <span className="sr-only">{spokenDay(d)}</span>
                <span
                  aria-hidden="true"
                  className={`rounded-full px-1.5 text-[12px] font-semibold tabular-nums ${isToday ? 'bg-[var(--coral-strong)] text-white' : 'text-[var(--ink-2)]'}`}
                >
                  {label}
                </span>
              </h3>
              {list.length > 0 && (
                <ul className={`m-0 grid list-none gap-1 p-0 ${past ? 'opacity-60' : ''}`}>
                  {list.map((it) => (
                    <li key={itemKey(it)} className="min-w-0">
                      {tall ? <Card it={it} /> : <Chip it={it} />}
                    </li>
                  ))}
                </ul>
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}
