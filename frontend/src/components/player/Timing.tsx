/**
 * @file Timing.tsx
 * @description Subtitle timing, the player's popover: move the subtitle on screen earlier or later while the film
 * keeps playing (a slider from 10 s earlier to 10 s later, and ±0.5 / ±0.1 s), "Press when you hear the next line"
 * (Reel shows the next line, you press when you hear it, the offset follows), and a frame-rate change for subtitles
 * that drift more and more (25 → 23.976). Then Save for everyone (a fixed copy beside the file; the original goes to
 * the replaced folder) or Only while I watch now (nothing leaves this player). Reset puts it back.
 * Rules: the cues move at once (controller.setTiming); saving works for a subtitle beside the file, not one inside
 * it or a preview, and says so; nothing here while casting (the Chromecast draws its own subtitles).
 * Used by: Stage.tsx (panel 'timing', opened from the subtitle menu or ?timing=1).
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons';
import { messageOf } from '@/api/client';
import { toast } from '@/stores/toast';
import { usePlayback } from './context';
import { NO_TIMING, usePlayer } from './store';

const RATES: { id: string; label: string; from: number; to: number }[] = [
  { id: 'none', label: 'As it is', from: 0, to: 0 },
  { id: '25-23.976', label: '25 → 23.976', from: 25, to: 23.976 },
  { id: '23.976-25', label: '23.976 → 25', from: 23.976, to: 25 },
  { id: '24-23.976', label: '24 → 23.976', from: 24, to: 23.976 },
  { id: '23.976-24', label: '23.976 → 24', from: 23.976, to: 24 },
  { id: '25-24', label: '25 → 24', from: 25, to: 24 },
  { id: '24-25', label: '24 → 25', from: 24, to: 25 },
];

const RANGE = 10;

/** "+1.8 s later", "0.5 s earlier", "In time". */
function offsetWords(offset: number): string {
  const v = Math.round(offset * 10) / 10;
  if (v === 0) return 'As it is';
  return v > 0 ? `+${v.toFixed(1)} s later` : `${Math.abs(v).toFixed(1)} s earlier`;
}

export function TimingPanel() {
  const ctl = usePlayback();
  const plan = usePlayer((s) => s.plan);
  const subtitle = usePlayer((s) => s.subtitle);
  const timing = usePlayer((s) => s.timing);
  const casting = usePlayer((s) => s.cast.phase === 'casting');
  const setPanel = usePlayer((s) => s.setPanel);
  const [scope, setScope] = useState<'everyone' | 'me'>('everyone');
  const [armed, setArmed] = useState<{ text: string; at: number } | null>(null);
  const [saving, setSaving] = useState(false);

  const track = plan?.subtitles.find((t) => t.id === subtitle) ?? null;
  const beside = !!track && track.id.startsWith('s');
  const rate = RATES.find((r) => r.from === timing.fpsFrom && r.to === timing.fpsTo) ?? RATES[0];
  const changed = timing.offset !== 0 || timing.fpsFrom !== 0;
  // Only a subtitle beside the file can be fixed for everyone.
  const who = beside ? scope : 'me';
  const nudge = (by: number) => ctl.setTiming({ ...timing, offset: Math.max(-RANGE * 6, Math.min(RANGE * 6, Math.round((timing.offset + by) * 10) / 10)) });

  if (casting || !track) {
    return (
      <div className="lp-menu lp-timing" role="dialog" aria-label="Subtitle timing">
        <div className="lp-timing-head">
          <b>Subtitle timing</b>
        </div>
        <p className="lp-timing-note">{casting ? 'Timing can be changed in this browser, not while casting.' : 'Turn a subtitle on first, in the subtitle menu.'}</p>
      </div>
    );
  }

  const listen = () => {
    if (armed) {
      ctl.heardLine(armed.at);
      setArmed(null);
      return;
    }
    const line = ctl.nextLine();
    if (!line) {
      toast('There is no next line in this subtitle.');
      return;
    }
    setArmed(line);
  };

  const save = async () => {
    if (who === 'me') {
      setPanel(null);
      if (changed) toast('The new timing stays in this player until it closes.');
      return;
    }
    setSaving(true);
    try {
      await ctl.saveTiming();
      toast('Subtitles fixed for everyone. The original is in the replaced folder.');
      setPanel(null);
    } catch (err) {
      toast.error(messageOf(err));
    } finally {
      setSaving(false);
    }
  };

  // The slider shows ±10 s; the buttons can go further (up to a minute), the slider then stays at its end.
  const sliderValue = Math.max(-RANGE, Math.min(RANGE, timing.offset));
  const fill = (sliderValue / RANGE) * 50;

  return (
    <div className="lp-menu lp-timing" role="dialog" aria-label="Subtitle timing">
      <div className="lp-timing-head">
        <b>{track.label}</b>
        <span>Subtitle timing</span>
      </div>
      <div className="lp-timing-offset">
        <div className="lp-timing-scale">
          <span>Earlier</span>
          <output aria-live="polite">{offsetWords(timing.offset)}</output>
          <span>Later</span>
        </div>
        <div className="lp-timing-track" style={{ ['--from' as string]: `${50 + Math.min(0, fill)}%`, ['--to' as string]: `${50 + Math.max(0, fill)}%` }}>
          <input
            type="range"
            min={-RANGE}
            max={RANGE}
            step={0.1}
            value={sliderValue}
            aria-label="Move the subtitles (seconds, later is positive)"
            onChange={(e) => ctl.setTiming({ ...timing, offset: Math.round(Number(e.target.value) * 10) / 10 })}
          />
        </div>
        <div className="lp-timing-steps">
          {[-0.5, -0.1, 0.1, 0.5].map((by) => (
            <button key={by} type="button" className="lp-timing-btn" onClick={() => nudge(by)}>
              {by > 0 ? `+${by}` : `−${Math.abs(by)}`} s
            </button>
          ))}
        </div>
      </div>
      <button type="button" className={`lp-timing-listen${armed ? ' is-armed' : ''}`} onClick={listen}>
        <LineIcon name="waves" size={17} inherit />
        <span>{armed ? 'Press now: you hear this line' : 'Press when you hear the next line'}</span>
      </button>
      {armed && (
        <p className="lp-timing-line">
          Listen for “{armed.text || '…'}”{' '}
          <button type="button" className="lp-timing-link" onClick={() => setArmed(null)}>
            Cancel
          </button>
        </p>
      )}
      <label className="lp-timing-rate">
        <span>Frame rate</span>
        <select
          value={rate.id}
          onChange={(e) => {
            const r = RATES.find((x) => x.id === e.target.value) ?? RATES[0];
            ctl.setTiming({ ...timing, fpsFrom: r.from, fpsTo: r.to });
          }}
        >
          {RATES.map((r) => (
            <option key={r.id} value={r.id}>
              {r.label}
            </option>
          ))}
        </select>
      </label>
      <fieldset className="lp-timing-scope">
        <legend className="sr-only">Who gets the new timing</legend>
        <label>
          <input type="radio" name="lp-timing-scope" checked={who === 'everyone'} disabled={!beside} onChange={() => setScope('everyone')} />
          <span>Save for everyone</span>
        </label>
        <label>
          <input type="radio" name="lp-timing-scope" checked={who === 'me'} onChange={() => setScope('me')} />
          <span>Only while I watch now</span>
        </label>
        {!beside && (
          <p className="lp-timing-note">
            {track.id.startsWith('p') ? 'This is a preview: choose it first to save a fix for everyone.' : 'This subtitle is inside the file, so the fix stays in this player.'}
          </p>
        )}
      </fieldset>
      <div className="lp-timing-acts">
        <button type="button" className="lp-timing-ghost" disabled={!changed} onClick={() => ctl.setTiming(NO_TIMING)}>
          Reset
        </button>
        <button type="button" className="lp-timing-save" disabled={saving || (who === 'everyone' && !changed)} onClick={() => void save()}>
          {saving ? 'Saving…' : who === 'everyone' ? 'Save' : 'Done'}
        </button>
      </div>
    </div>
  );
}
