/**
 * @file storage-keys.ts
 * @description Every localStorage key Reel uses, in one place. Renaming one forgets what it held on every device.
 * Used by: api/session, stores, the player.
 */
export const KEYS = {
  authToken: 'reel.token',
  theme: 'reel.theme',
  device: 'reel.device',
  volume: 'reel.player.volume',
  subtitleSize: 'reel.player.subtitle_size',
  paneCollapsed: 'reel.pane.collapsed',
  importFilesPath: 'reel.import_files.path',
  suiteInfo: 'reel.suite-info',
  yardSignIn: 'reel.yard-signin',
  signInReturn: 'reel.sign-in-return',
  yardAuto: 'reel.yard-auto', // sessionStorage: set once Continue with Yard started on its own on a public name, so a refusal does not loop
} as const;
