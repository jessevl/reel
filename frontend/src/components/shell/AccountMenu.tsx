/**
 * @file AccountMenu.tsx
 * @description Reel's account button for the rail's foot: Frameer's `RailAccount` with Reel's stores. The button is the person's avatar; the menu holds their name and e-mail ("Signed in with Yard" when Yard manages Reel), the theme on this device, "Your account" (Settings › Account), "Yard account ↗" when managed, and Sign out. On a phone the same menu opens as a bottom sheet (RailAccount follows the window width); a phone reaches it from Settings › Account, which has the same Sign out.
 * Used by: AppShell (RailFoot).
 */
import { useNavigate } from '@tanstack/react-router';
import { RailAccount } from '@frameer/shell';
import { HUE_NAMES, type HueName } from '@frameer/lib/hues';
import { useAuth } from '@/stores/auth';
import { useSuiteInfo } from '@/stores/suite';
import { useTheme } from '@/stores/theme';

/** One hue per person, from their id, so they look the same on every screen. */
function personHue(id: string): HueName {
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return HUE_NAMES[h % HUE_NAMES.length];
}

export function AccountMenu() {
  const me = useAuth((s) => s.me);
  const logout = useAuth((s) => s.logout);
  const theme = useTheme((s) => s.theme);
  const setTheme = useTheme((s) => s.set);
  const suite = useSuiteInfo();
  const navigate = useNavigate();
  const person = me?.person;
  return (
    <RailAccount
      person={{ name: person?.name || person?.email || 'Account', email: person?.email, hue: personHue(person?.id ?? '') }}
      theme={theme}
      onTheme={setTheme}
      onYourAccount={() => void navigate({ to: '/settings/$section', params: { section: 'account' } })}
      onSignOut={() => {
        logout();
        void navigate({ to: '/login' });
      }}
      managed={suite.managed}
      yardAccountHref={suite.managed ? `${suite.yardUrl}/account` : undefined}
    />
  );
}
