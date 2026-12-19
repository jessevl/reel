/**
 * @file LogsScreen.tsx
 * @description Settings › Logs and schedules (admins): one page with a Logs | Schedules switch in the bar (above the
 * content on a phone). Logs is Reel's own log in plain sentences; Schedules is every background job with how often
 * it runs, its last and next run, and Run now. The tab is in the address (`?tab=schedules`), so Health's link to the
 * jobs opens it.
 * Used by: SettingsScreen (the "logs" section).
 */
import { useState, type ReactNode } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { Segmented, type SegmentedOption } from '@frameer/components';
import { useIsMobile } from '@frameer/shell';
import { Page } from '@/components/ui/Bar';
import { LogsView } from './LogsView';
import { SchedulesView } from './SchedulesView';
import './logs.css';

type Tab = 'logs' | 'schedules';

const TABS: SegmentedOption<Tab>[] = [
  { id: 'logs', label: 'Logs' },
  { id: 'schedules', label: 'Schedules' },
];

/** What a tab says in the stage's status line. */
export interface StatusLine {
  parts: string[];
  right: string;
}

export function LogsScreen() {
  const phone = useIsMobile();
  const search = useSearch({ from: '/_app/settings/$section' });
  const navigate = useNavigate();
  const tab: Tab = search.tab === 'schedules' ? 'schedules' : 'logs';
  const [status, setStatus] = useState<StatusLine>({ parts: [], right: '' });
  const choose = (next: Tab) =>
    void navigate({ to: '/settings/$section', params: { section: 'logs' }, search: next === 'schedules' ? { tab: 'schedules' } : {}, replace: true });
  const tabs = <Segmented label="Show" options={TABS} value={tab} onChange={choose} className={phone ? 'w-full' : undefined} />;
  let body: ReactNode = tab === 'logs' ? <LogsView onStatus={setStatus} /> : <SchedulesView onStatus={setStatus} />;
  if (phone) {
    body = (
      <>
        <div className="lg-phone-tabs">{tabs}</div>
        {body}
      </>
    );
  }
  return (
    <Page
      title="Logs and schedules"
      parent={{ label: 'Settings', href: '/settings' }}
      count={phone ? undefined : tab === 'logs' ? 'Logs' : 'Schedules'}
      actions={phone ? undefined : tabs}
      status={status.parts}
      statusRight={status.right}
      bleed
    >
      <div className="lg-root">{body}</div>
    </Page>
  );
}
