/**
 * @file PlaybackSection.tsx
 * @description Settings › Playback, for everyone (Frameer's settings kit): how Reel plays for you: the audio language
 * it picks, when subtitles show (as three choices, each with its line) and in which language, and whether the next
 * episode starts by itself.
 * Rules: these are the person's own (PATCH /me preferences), saved as they are chosen. The defaults are the server's:
 * Original audio, subtitles Always, in English, the next episode on.
 * Used by: SettingsScreen.
 */
import { ChoiceRows, Group, SelectRow, SwitchRow } from '@frameer/settings';
import { reel } from '@/api/reel';
import type { Me } from '@/api/types';
import { useAuth } from '@/stores/auth';
import { useSaving } from '../store';
import { LANGUAGES } from '../languages';

type PrefKey = keyof Me['preferences'];
type SubtitleMode = 'off' | 'auto' | 'always';

const AUDIO = [{ value: 'original', label: 'Original language' }, ...LANGUAGES];

const SUBTITLE_MODES = [
  { id: 'always', label: 'Always', hint: 'Subtitles show on every title.' },
  { id: 'auto', label: 'When the language is not mine', hint: 'Only when the audio that plays is not in your subtitle language.' },
  { id: 'off', label: 'Off', hint: 'Turn them on in the player when you want them.' },
] as const;

export function PlaybackSection() {
  const me = useAuth((s) => s.me);
  const saving = useSaving();
  if (!me) return null;
  const prefs = me.preferences;
  const pref = (key: PrefKey, def: string) => {
    const v = prefs[key];
    return typeof v === 'string' && v ? v : def;
  };
  const mode = pref('player.subtitles', 'always') as SubtitleMode;

  const savePref = async (preferences: Partial<Record<PrefKey, unknown>>) => {
    const out = await saving(() => reel.updateMe({ preferences }));
    if (out) useAuth.setState({ me: out });
  };

  return (
    <div className="space-y-6">
      <Group title="Audio">
        <SelectRow line="sound" label="Audio language" hint="When a file has more than one track." value={pref('player.audio_lang', 'original')} options={AUDIO} onChange={(v) => void savePref({ 'player.audio_lang': v })} />
      </Group>

      <Group title="Subtitles">
        <ChoiceRows label="When subtitles show" choices={SUBTITLE_MODES} value={mode} onChange={(v) => void savePref({ 'player.subtitles': v })} />
        <SelectRow line="text" label="Subtitle language" hint="The language you read them in." value={pref('player.subtitle_lang', 'en')} options={LANGUAGES} onChange={(v) => void savePref({ 'player.subtitle_lang': v })} />
      </Group>

      <Group title="Series">
        <SwitchRow
          line="skip"
          label="Play the next episode automatically"
          hint="After a short countdown."
          on={prefs['player.autoplay_next'] !== false}
          onChange={(v) => void savePref({ 'player.autoplay_next': v })}
        />
      </Group>
    </div>
  );
}
