/**
 * @file Controls.tsx
 * @description The player's bars. Top: back to the title, what is playing, and the Play on TV, AirPlay and Cast buttons
 * (Play on TV when a TV is paired with Reel; the other two only when the browser reports a device). Bottom: the scrubber, play/pause, back and forward 10 s, volume, time,
 * and the subtitle, audio, report a problem (the flag), speed, info, picture-in-picture and fullscreen buttons. Rules: every button has an
 * aria-label naming what it does now ("Pause", "Stop casting"); while casting the same controls drive the TV and the
 * ones that only make sense locally (speed, picture in picture, fullscreen) step aside.
 * Used by: Stage.tsx.
 */
import { LineIcon, type LineName } from '@frameer/icons';
import type { ReactNode } from 'react';
import { clock } from '@/lib/format';
import { usePlayback } from './context';
import { AudioMenu, SpeedMenu, SubtitleMenu, TvMenu } from './Menus';
import { useOpenReport } from './openReport';
import { Scrubber } from './Scrubber';
import { usePlayer, type Panel } from './store';
import { canPictureInPicture, hasAirPlay } from './webkit';
import './icons';

function IconButton({ icon, label, onClick, pressed, expanded, disabled, className, children }: {
  icon: LineName;
  label: string;
  onClick: () => void;
  pressed?: boolean;
  expanded?: boolean;
  disabled?: boolean;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <button
      type="button"
      className={`lp-icon${className ? ` ${className}` : ''}`}
      aria-label={label}
      title={label}
      aria-pressed={pressed}
      aria-expanded={expanded}
      aria-haspopup={expanded === undefined ? undefined : 'menu'}
      disabled={disabled}
      onClick={onClick}
    >
      <LineIcon name={icon} size={22} inherit />
      {children}
    </button>
  );
}

export function TopBar({ onBack }: { onBack: () => void }) {
  const ctl = usePlayback();
  const plan = usePlayer((s) => s.plan);
  const airplay = usePlayer((s) => s.airplay);
  const cast = usePlayer((s) => s.cast);
  const engine = usePlayer((s) => s.engine);
  const tvs = usePlayer((s) => s.tvs);
  const tvPanel = usePlayer((s) => s.panel === 'tv');
  const onTv = cast.kind === 'tv' && cast.phase === 'casting';
  const shown = onTv ? cast.plan?.item : plan?.item;
  const item = shown ?? plan?.item;
  const castLabel = cast.phase === 'casting' ? `Stop casting to ${cast.device || 'the Chromecast'}` : cast.phase === 'connecting' ? 'Connecting to a Chromecast' : 'Cast to a TV';
  return (
    <header className="lp-top">
      <IconButton icon="chevronleft" label="Back to the title" onClick={onBack} />
      <div className="lp-top-title">
        {item && (
          <>
            <b>{item.title}</b>
            {item.subtitle && <span>{item.subtitle}</span>}
          </>
        )}
      </div>
      <div className="lp-top-actions">
        {tvs.length > 0 && engine !== 'none' && (cast.phase !== 'casting' || onTv) && (
          <div className="lp-menu-anchor">
            <IconButton
              icon="tvplay"
              label={onTv ? `Stop playing on ${cast.device}` : tvs.length === 1 ? `Play on ${tvs[0].name}` : 'Play on a TV'}
              pressed={onTv}
              expanded={tvs.length > 1 && !onTv ? tvPanel : undefined}
              className={onTv ? 'is-on' : undefined}
              onClick={() => ctl.tvButton()}
            />
            {tvPanel && <TvMenu />}
          </div>
        )}
        {hasAirPlay() && airplay.available && engine !== 'none' && cast.phase !== 'casting' && (
          <IconButton icon="airplay" label={airplay.active ? 'AirPlay: choose another device' : 'AirPlay'} pressed={airplay.active} onClick={() => ctl.showAirPlayPicker()} />
        )}
        {cast.phase !== 'unavailable' && !onTv && (
          <IconButton
            icon="castscreen"
            label={castLabel}
            pressed={cast.phase === 'casting'}
            disabled={cast.phase === 'connecting'}
            className={cast.phase === 'casting' ? 'is-on' : undefined}
            onClick={() => void ctl.castButton()}
          />
        )}
      </div>
    </header>
  );
}

function MenuButton({ panel, icon, label, children }: { panel: Exclude<Panel, null>; icon: LineName; label: string; children?: ReactNode }) {
  const open = usePlayer((s) => s.panel === panel);
  const toggle = usePlayer((s) => s.togglePanel);
  return <IconButton icon={icon} label={label} expanded={open} onClick={() => toggle(panel)} className={open ? 'is-on' : undefined}>{children}</IconButton>;
}

export function BottomBar({ onFullscreen }: { onFullscreen: () => void }) {
  const ctl = usePlayback();
  const paused = usePlayer((s) => s.paused);
  const ended = usePlayer((s) => s.ended);
  const time = usePlayer((s) => s.time);
  const duration = usePlayer((s) => s.duration);
  const volume = usePlayer((s) => s.volume);
  const muted = usePlayer((s) => s.muted);
  const rate = usePlayer((s) => s.rate);
  const panel = usePlayer((s) => s.panel);
  const fullscreen = usePlayer((s) => s.fullscreen);
  const pip = usePlayer((s) => s.pip);
  const subtitle = usePlayer((s) => s.subtitle);
  const casting = usePlayer((s) => s.cast.phase === 'casting');
  const plan = usePlayer((s) => (s.cast.phase === 'casting' ? s.cast.plan : s.plan));
  const audioCount = plan?.audio.length ?? 0;
  const quiet = muted || volume === 0;
  const pipOk = !casting && canPictureInPicture();
  const openReport = useOpenReport();
  return (
    <div className="lp-bottom">
      {panel === 'subtitles' && <SubtitleMenu />}
      {panel === 'audio' && <AudioMenu />}
      {panel === 'speed' && <SpeedMenu />}
      <Scrubber />
      <div className="lp-row">
        <button type="button" className="lp-play" aria-label={paused ? (ended ? 'Play again' : 'Play') : 'Pause'} onClick={() => ctl.togglePlay()}>
          <LineIcon name={paused ? 'play' : 'pause'} size={24} inherit />
        </button>
        <IconButton icon="replay10" label="Back 10 seconds" className="lp-wide" onClick={() => ctl.skip(-10)} />
        <IconButton icon="forward10" label="Forward 10 seconds" className="lp-wide" onClick={() => ctl.skip(10)} />
        <div className="lp-volume lp-wide">
          <IconButton icon={quiet ? 'mute' : 'sound'} label={quiet ? 'Unmute' : 'Mute'} onClick={() => ctl.toggleMute()} />
          <input
            className="lp-volume-range"
            type="range"
            min={0}
            max={1}
            step={0.05}
            value={muted ? 0 : volume}
            aria-label="Volume"
            onChange={(e) => ctl.setVolume(Number(e.currentTarget.value))}
          />
        </div>
        <span className="lp-time" aria-live="off">
          {clock(time)} <span className="lp-time-total">/ {clock(duration)}</span>
        </span>
        <span className="lp-grow" />
        <MenuButton panel="subtitles" icon="captions" label={subtitle ? 'Subtitles (on)' : 'Subtitles (off)'}>
          {subtitle && <i className="lp-dot" aria-hidden="true" />}
        </MenuButton>
        {audioCount > 1 && <MenuButton panel="audio" icon="sound" label="Audio track" />}
        <IconButton icon="flag" label="Report a problem" expanded={panel === 'report'} className={panel === 'report' ? 'is-on' : undefined} onClick={openReport} />
        {!casting && (
          <button type="button" className={`lp-icon lp-rate lp-wide${panel === 'speed' ? ' is-on' : ''}`} aria-label={`Speed (${rate}×)`} aria-expanded={panel === 'speed'} aria-haspopup="menu" onClick={() => usePlayer.getState().togglePanel('speed')}>
            {rate}×
          </button>
        )}
        <MenuButton panel="info" icon="info" label="Playback info" />
        {pipOk && <IconButton icon="pip" label={pip ? 'Leave picture in picture' : 'Picture in picture'} pressed={pip} className="lp-wide" onClick={() => ctl.togglePictureInPicture()} />}
        {!casting && <IconButton icon={fullscreen ? 'shrink' : 'fullscreen'} label={fullscreen ? 'Leave full screen' : 'Full screen'} onClick={onFullscreen} />}
      </div>
    </div>
  );
}
