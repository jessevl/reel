/**
 * @file AppShell.test.tsx
 * @description The pane's heading in line with the bar: while Settings' pane docks, the frame draws "Settings" as the
 * pane's heading row and the page's breadcrumb starts below it (the section crumb is left out); collapsed with
 * Ctrl + backslash, the floating pane shows the same heading and the breadcrumb keeps Settings. A page whose parent
 * is not the docked section keeps it, and the pane's content draws no heading of its own. The rail's app switcher
 * shows the other installed suite apps from /api/suite/apps, and nothing when the list is empty.
 * Used by: vitest.
 */
import { act, render, screen, within } from '@testing-library/react';
import { createMemoryHistory, createRootRoute, createRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetSuiteApps } from '@frameer/shell';
import { Page } from '@/components/ui/Bar';
import { useUI } from '@/stores/ui';
import { AppShell } from './AppShell';

async function renderShell(path: string) {
  const root = createRootRoute({ component: AppShell });
  const section = createRoute({
    getParentRoute: () => root,
    path: '/settings/$section',
    component: () => (
      <Page title="Account" parent={{ label: 'Settings', href: '/settings' }}>
        <p>Account settings</p>
      </Page>
    ),
  });
  const title = createRoute({
    getParentRoute: () => root,
    path: '/title/$id',
    component: () => (
      <Page title="Severance" parent={{ label: 'Series', href: '/series' }}>
        <p>A series</p>
      </Page>
    ),
  });
  const router = createRouter({ routeTree: root.addChildren([section, title]), history: createMemoryHistory({ initialEntries: [path] }) });
  await act(() => router.load());
  render(<RouterProvider router={router} />);
  await screen.findByText(/Account settings|A series/);
}

/** The breadcrumb in the docked bar, as its text. */
function crumbText(): string {
  const bar = document.querySelector('[data-docked-bar]');
  if (!bar) throw new Error('no docked bar');
  return bar.textContent ?? '';
}

describe('AppShell pane heading', () => {
  beforeEach(() => {
    localStorage.clear();
    useUI.setState({ paneCollapsed: false, compactPaneOpen: false });
  });

  it('names the section in the docked pane head and leaves it out of the breadcrumb', async () => {
    await renderShell('/settings/account');
    const aside = screen.getByRole('complementary', { name: 'Settings' });
    const head = aside.querySelector('[data-frame-pane-head]');
    expect(head).not.toBeNull();
    expect(within(head as HTMLElement).getByRole('heading', { level: 2, name: 'Settings' })).toBeTruthy();
    // One h2 in the pane: the frame's row, none in the pane's own content.
    expect(within(aside).getAllByRole('heading', { level: 2 })).toHaveLength(1);
    expect(crumbText()).toContain('Account');
    expect(crumbText()).not.toContain('Settings');
  });

  it('keeps Settings as the first crumb while the pane floats, which shows the same heading', async () => {
    useUI.setState({ paneCollapsed: true, compactPaneOpen: true });
    await renderShell('/settings/account');
    expect(screen.queryByRole('complementary', { name: 'Settings' })).toBeNull();
    const head = document.querySelector('[data-frame-pane-head]');
    expect(head).not.toBeNull();
    // Hidden from the tree until the floating pane's slide-in frame has run.
    expect(within(head as HTMLElement).getByRole('heading', { level: 2, name: 'Settings', hidden: true })).toBeTruthy();
    const bar = document.querySelector('[data-docked-bar]') as HTMLElement;
    expect(within(bar).getByRole('link', { name: 'Settings' }).getAttribute('href')).toBe('/settings');
  });

  it('keeps a parent that is not a docked section (a title page has no pane)', async () => {
    await renderShell('/title/t1');
    expect(document.querySelector('[data-frame-pane-head]')).toBeNull();
    const bar = document.querySelector('[data-docked-bar]') as HTMLElement;
    expect(within(bar).getByRole('link', { name: 'Series' }).getAttribute('href')).toBe('/series');
  });
});

describe('AppShell app switcher', () => {
  afterEach(() => {
    resetSuiteApps();
    vi.unstubAllGlobals();
  });

  const answer = (apps: unknown[]) => vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ apps }), { status: 200 })));

  beforeEach(() => resetSuiteApps());

  it('lists the other suite apps in the rail', async () => {
    answer([
      { id: 'yard', name: 'Yard', url: 'https://yard.example.test' },
      { id: 'reel', name: 'Reel', url: 'https://reel.example.test' },
    ]);
    await renderShell('/title/t1');
    const button = await screen.findByTestId('app-switcher');
    act(() => button.click());
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: /Yard/ }).getAttribute('href')).toBe('https://yard.example.test');
    expect(within(menu).queryByRole('menuitem', { name: /Reel/ })).toBeNull();
  });

  it('draws no switcher when no other app is listed', async () => {
    answer([]);
    await renderShell('/title/t1');
    await act(() => Promise.resolve());
    expect(screen.queryByTestId('app-switcher')).toBeNull();
  });
});
