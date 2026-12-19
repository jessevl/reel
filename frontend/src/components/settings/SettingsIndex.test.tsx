/**
 * @file SettingsIndex.test.tsx
 * @description The phone's Settings list ends with the other installed suite apps (a phone has no rail for the app
 * switcher), and shows no list when Yard listed none. The list API, the section list and the page frame are stubbed.
 * Used by: vitest.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { resetSuiteApps } from '@frameer/shell';
import { SettingsIndex } from './SettingsIndex';

const suite = vi.hoisted(() => ({ apps: [] as unknown[] }));
vi.mock('@/api/reel', () => ({ reel: { suiteApps: () => Promise.resolve({ apps: suite.apps }) } }));
vi.mock('@frameer/shell', async (original) => ({ ...(await original<typeof import('@frameer/shell')>()), useIsMobile: () => true }));
vi.mock('@/components/ui/Bar', () => ({ Page: ({ children }: { children: React.ReactNode }) => <main>{children}</main> }));
vi.mock('./SettingsNav', () => ({ PhoneSettingsNav: () => <p>sections</p>, SettingsVersion: () => <p>Reel 0.1.0</p> }));
vi.mock('@/stores/auth', () => ({ useIsAdmin: () => false }));
vi.mock('@tanstack/react-router', () => ({ Navigate: () => null }));

describe('SettingsIndex on a phone', () => {
  beforeEach(() => resetSuiteApps());

  it('lists the other suite apps below the sections', async () => {
    suite.apps = [{ id: 'drift', url: 'https://drift.test' }];
    render(<SettingsIndex />);
    expect((await screen.findByTestId('suite-apps-drift')).getAttribute('href')).toBe('https://drift.test');
  });

  it('draws nothing without another app', async () => {
    suite.apps = [];
    render(<SettingsIndex />);
    await screen.findByText('Reel 0.1.0');
    await Promise.resolve();
    expect(screen.queryByTestId('suite-apps-list')).toBeNull();
  });
});
