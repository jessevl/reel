/**
 * @file anchor.ts
 * @description The anchor id of a setting's row, made from its label ("Keep replaced files" → "set-keep-replaced-files"),
 * so search can link straight to a setting (`/settings/library#set-keep-replaced-files`).
 * Used by: kit (Row), SettingsScreen (jump to a setting), search/settingsIndex.
 */
export function settingAnchor(label: string): string {
  return `set-${label.toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')}`;
}
