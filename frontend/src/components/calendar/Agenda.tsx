/**
 * @file Agenda.tsx
 * @description The calendar as a list: only the days that have something, each under "Today", "Tomorrow" or its
 * weekday and date, each item a row with the poster, the title, the episode code and name (or "Digital release",
 * "In cinemas") and its state chip. The whole row is a link to the title page.
 *
 * Rules: days before today stay in the list (an episode that aired on Monday may still be wanted) but are dimmed, so the
 * eye lands on what is next. Today's heading is in coral ink: it is the current item.
 * Used by: CalendarScreen (the default on the phone, a choice on the desktop).
 */
import type { CalendarItem } from '@/api/types';
import { Picture } from '@/components/ui/Picture';
import { StateChip } from '@/components/ui/StateChip';
import { agendaHeading, spokenDay } from './dates';
import { itemKey, itemLine } from './itemWords';
import { TitleLink } from '@/components/title/links';

export function Agenda({ items, today }: { items: CalendarItem[]; today: string }) {
  const days: { date: string; items: CalendarItem[] }[] = [];
  for (const it of [...items].sort((a, b) => a.date.localeCompare(b.date))) {
    const date = it.date.slice(0, 10);
    const last = days[days.length - 1];
    if (last && last.date === date) last.items.push(it);
    else days.push({ date, items: [it] });
  }

  return (
    <div className="grid gap-5">
      {days.map((d) => {
        const past = d.date < today;
        const isToday = d.date === today;
        return (
          <section key={d.date} aria-label={spokenDay(d.date)} className={past ? 'opacity-60' : undefined}>
            <h3
              className="m-0 mb-1.5 text-[13px] font-semibold"
              style={{ color: isToday ? 'var(--coral-ink)' : 'var(--ink-2)' }}
              aria-current={isToday ? 'date' : undefined}
            >
              {agendaHeading(d.date, today)}
            </h3>
            <ul className="reel-list m-0 list-none p-0">
              {d.items.map((it) => (
                <li key={itemKey(it)}>
                  <TitleLink kind={it.kind === 'film' ? 'film' : 'series'} tmdbId={it.tmdb_id} id={it.title_id} className="flex items-center gap-3 px-3.5 py-2 hover:bg-[var(--hover)]">
                    <div className="w-[34px] flex-none">
                      <Picture path={it.poster} size="w92" alt="" fallback="" />
                    </div>
                    <div className="grid min-w-0 flex-1">
                      <span className="truncate text-[14px] font-[560] text-[var(--ink)]">{it.title}</span>
                      <span className="truncate text-[12.5px] text-[var(--ink-2)]">{itemLine(it)}</span>
                    </div>
                    <StateChip state={it.state} />
                  </TitleLink>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
