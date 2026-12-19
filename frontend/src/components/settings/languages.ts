/**
 * @file languages.ts
 * @description The languages Settings offers, as the server stores them: ISO 639-1 codes for audio, subtitles and
 * profiles ("nl"; files' "dut"/"nld" are normalised to it by the server), TMDB's language-region tags for metadata
 * ("nl-NL") and two-letter countries for the region. Each named in its own language, so a person finds theirs.
 * Used by: PlaybackSection, ServicesSection, SubtitlesSection, ProfileDialog.
 */
/** One choice of a list, as Frameer's Select takes it. */
export interface Choice {
  value: string;
  label: string;
}

export const LANGUAGES: Choice[] = [
  { value: 'en', label: 'English' },
  { value: 'nl', label: 'Nederlands' },
  { value: 'de', label: 'Deutsch' },
  { value: 'fr', label: 'Français' },
  { value: 'es', label: 'Español' },
  { value: 'it', label: 'Italiano' },
  { value: 'pt', label: 'Português' },
  { value: 'sv', label: 'Svenska' },
  { value: 'da', label: 'Dansk' },
  { value: 'no', label: 'Norsk' },
  { value: 'fi', label: 'Suomi' },
  { value: 'pl', label: 'Polski' },
  { value: 'tr', label: 'Türkçe' },
  { value: 'ja', label: '日本語' },
  { value: 'ko', label: '한국어' },
  { value: 'zh', label: '中文' },
];

export function languageName(code: string): string {
  if (code === 'original') return 'Original';
  return LANGUAGES.find((l) => l.value === code)?.label ?? code.toUpperCase();
}

export const METADATA_LANGUAGES: Choice[] = [
  { value: 'en-US', label: 'English (US)' },
  { value: 'en-GB', label: 'English (UK)' },
  { value: 'nl-NL', label: 'Nederlands' },
  { value: 'nl-BE', label: 'Nederlands (België)' },
  { value: 'de-DE', label: 'Deutsch' },
  { value: 'fr-FR', label: 'Français' },
  { value: 'es-ES', label: 'Español' },
  { value: 'it-IT', label: 'Italiano' },
  { value: 'sv-SE', label: 'Svenska' },
  { value: 'da-DK', label: 'Dansk' },
];

export const REGIONS: Choice[] = [
  { value: 'US', label: 'United States' },
  { value: 'GB', label: 'United Kingdom' },
  { value: 'BE', label: 'België' },
  { value: 'DE', label: 'Deutschland' },
  { value: 'FR', label: 'France' },
  { value: 'ES', label: 'España' },
  { value: 'IT', label: 'Italia' },
  { value: 'NL', label: 'Nederland' },
  { value: 'SE', label: 'Sverige' },
  { value: 'DK', label: 'Danmark' },
];
