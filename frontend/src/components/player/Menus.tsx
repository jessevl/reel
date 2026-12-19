/**
 * @file Menus.tsx
 * @description The player's popover menus (subtitles with their size and the way to Subtitle timing, audio tracks, speed) and the Playback info
 * panel that says how the file plays: method, the server's reason, video, audio, delivery and the file summary.
 * Rules: one menu open at a time (store.panel); choices are radio items; an audio track the device can't decode is
 * shown but disabled; choosing another audio track re-plans at the same position (controller.setAudio).
 * Used by: Stage.tsx.
 */
import type { ReactNode } from 'react';
import { usePlayback } from './context';
import { engineLabel, methodLabel, SPEEDS, SUBTITLE_SIZES } from './model';
import { usePlayer } from './store';

function Item({ checked, disabled, onSelect, children, hint }: { checked: boolean; disabled?: boolean; onSelect: () => void; children: ReactNode; hint?: string }) {
  return (
    <button type="button" role="menuitemradio" aria-checked={checked} disabled={disabled} className="lp-menu-item" onClick={onSelect} autoFocus={checked}>
      <span className="lp-menu-check" aria-hidden="true">
        {checked ? '✓' : ''}
      </span>
      <span className="lp-menu-label">{children}</span>
      {hint && <span className="lp-menu-hint">{hint}</span>}
    </button>
  );
}

function Menu({ label, children, top }: { label: string; children: ReactNode; top?: boolean }) {
  return (
    <div className={top ? 'lp-menu lp-menu-top' : 'lp-menu'} role="menu" aria-label={label}>
      {children}
    </div>
  );
}

export function SubtitleMenu() {
  const ctl = usePlayback();
  const plan = usePlayer((s) => (s.cast.phase === 'casting' ? s.cast.plan : s.plan));
  const tracks = plan?.subtitles ?? [];
  const current = usePlayer((s) => s.subtitle);
  const size = usePlayer((s) => s.subtitleSize);
  const setSize = usePlayer((s) => s.setSubtitleSize);
  const casting = usePlayer((s) => s.cast.phase === 'casting');
  const timing = usePlayer((s) => s.timing);
  const setPanel = usePlayer((s) => s.setPanel);
  return (
    <Menu label="Subtitles">
      <div className="lp-menu-head">Subtitles</div>
      <Item checked={current === null} onSelect={() => ctl.setSubtitle(null)}>
        Off
      </Item>
      {tracks.map((t) => (
        <Item key={t.id} checked={current === t.id} onSelect={() => ctl.setSubtitle(t.id)} hint={t.hi ? 'SDH' : undefined}>
          {t.label}
        </Item>
      ))}
      {tracks.length === 0 && <p className="lp-menu-empty">This file has no text subtitles. Image subtitles (PGS, VobSub) can’t be shown without re-encoding.</p>}
      {current !== null && !casting && (
        <button type="button" role="menuitem" className="lp-menu-item" onClick={() => setPanel('timing')}>
          <span className="lp-menu-check" aria-hidden="true" />
          <span className="lp-menu-label">Subtitle timing…</span>
          {(timing.offset !== 0 || timing.fpsFrom !== 0) && <span className="lp-menu-hint">changed</span>}
        </button>
      )}
      {!casting && (
        <>
          <div className="lp-menu-head">Size</div>
          <div className="lp-menu-sizes" role="group" aria-label="Subtitle size">
            {SUBTITLE_SIZES.map((s) => (
              <button key={s.id} type="button" className="lp-chip" aria-pressed={size === s.id} aria-label={s.label} onClick={() => setSize(s.id)}>
                {s.id.toUpperCase()}
              </button>
            ))}
          </div>
        </>
      )}
    </Menu>
  );
}

/** Which TV to play on, when more than one is paired with Reel. */
export function TvMenu() {
  const ctl = usePlayback();
  const tvs = usePlayer((s) => s.tvs);
  return (
    <Menu label="Play on a TV" top>
      <div className="lp-menu-head">Play on</div>
      {tvs.map((tv) => (
        <Item key={tv.id} checked={false} onSelect={() => void ctl.playOnTv(tv.id)} hint={tv.now ? 'playing' : undefined}>
          {tv.name}
        </Item>
      ))}
    </Menu>
  );
}

export function AudioMenu() {
  const ctl = usePlayback();
  const plan = usePlayer((s) => (s.cast.phase === 'casting' ? s.cast.plan : s.plan));
  const tracks = plan?.audio ?? [];
  const current = usePlayer((s) => s.audioStream);
  return (
    <Menu label="Audio">
      <div className="lp-menu-head">Audio</div>
      {tracks.map((t) => (
        <Item key={t.stream} checked={current === t.stream} disabled={!t.playable} onSelect={() => ctl.setAudio(t.stream)} hint={t.playable ? undefined : 'Can’t play here'}>
          {t.label}
        </Item>
      ))}
    </Menu>
  );
}

export function SpeedMenu() {
  const ctl = usePlayback();
  const rate = usePlayer((s) => s.rate);
  return (
    <Menu label="Speed">
      <div className="lp-menu-head">Speed</div>
      {SPEEDS.map((r) => (
        <Item key={r} checked={rate === r} onSelect={() => ctl.setRate(r)}>
          {r === 1 ? 'Normal' : `${r}×`}
        </Item>
      ))}
    </Menu>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  if (!children) return null;
  return (
    <div className="lp-info-row">
      <span>{label}</span>
      <span>{children}</span>
    </div>
  );
}

export function InfoPanel({ device }: { device: string }) {
  const local = usePlayer((s) => s.plan);
  const cast = usePlayer((s) => s.cast);
  const engine = usePlayer((s) => s.engine);
  const subtitle = usePlayer((s) => s.subtitle);
  const audioStream = usePlayer((s) => s.audioStream);
  const casting = cast.phase === 'casting' && cast.plan;
  const plan = casting ? cast.plan : local;
  if (!plan) return null;
  const audio = plan.audio.find((a) => a.stream === audioStream) ?? plan.audio.find((a) => a.selected);
  const sub = plan.subtitles.find((s) => s.id === subtitle);
  return (
    <section className="lp-info" aria-label="Playback">
      <b>Playback</b>
      <div>
        <span className={`lp-tag${plan.method === 'unplayable' ? ' is-bad' : ''}`}>{methodLabel(plan.method, plan.audio_convert)}</span>
      </div>
      <p className="lp-info-reason">{plan.reason}</p>
      <Row label="Video">{plan.video}</Row>
      <Row label="Audio">{audio?.label ?? (plan.audio.length ? '' : 'None')}</Row>
      <Row label="Subtitles">{sub ? sub.label : 'Off'}</Row>
      <Row label="Delivery">{casting ? (plan.hls ? 'HLS (fMP4) to the Chromecast' : 'File to the Chromecast') : engineLabel(engine, plan)}</Row>
      {plan.start_at > 0 && <Row label="Session starts at">{`${Math.round(plan.start_at)} s`}</Row>}
      <Row label="Playing on">{casting ? cast.device || 'Chromecast' : device}</Row>
      {plan.summary && <p className="lp-info-summary">{plan.summary}</p>}
    </section>
  );
}
