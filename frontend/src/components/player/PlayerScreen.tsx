/**
 * @file PlayerScreen.tsx
 * @description The /play/<file> screen, outside the signed-in shell: checks the sign-in itself (to /login when
 * there is none), then runs one Playback for the file (and episode, and ?t= start) on a full-screen dark stage.
 * Rules: the route keys this screen by file and episode, so the next episode gets a fresh controller (the old one
 * saves progress and lets its session go on unmount); the controller is started and destroyed by an effect, which
 * React may run twice in development (Playback allows that).
 * Used by: routes/play.$fileId.tsx.
 */
import { Navigate } from '@tanstack/react-router';
import { useEffect, useRef, useState } from 'react';
import { useAuth } from '@/stores/auth';
import { deviceLabel, PlaybackContext } from './context';
import { Playback } from './controller';
import { Stage } from './Stage';
import './player.css';

export interface PlayerScreenProps {
  fileId: string;
  episodeId?: string;
  start?: number;
  /** Open Subtitle timing once playing. */
  timing?: boolean;
  /** A subtitle from the chooser to play with. */
  preview?: { site: string; id: string; lang: string };
}

export function PlayerScreen(props: PlayerScreenProps) {
  const me = useAuth((s) => s.me);
  const checked = useAuth((s) => s.checked);
  const check = useAuth((s) => s.check);
  useEffect(() => {
    if (!checked) void check();
  }, [checked, check]);
  if (!checked) return <div className="lp-root lp-blank" role="status" aria-label="Loading" />;
  if (!me) return <Navigate to="/login" replace />;
  return <Player {...props} />;
}

function Player({ fileId, episodeId, start, timing, preview }: PlayerScreenProps) {
  const [device] = useState(deviceLabel);
  const [ctl] = useState(() => new Playback({ fileId, episodeId, start, device, timing, preview }));
  const videoRef = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    ctl.start(video);
    return () => ctl.destroy();
  }, [ctl]);
  return (
    <PlaybackContext.Provider value={ctl}>
      <Stage videoRef={videoRef} device={device} />
    </PlaybackContext.Provider>
  );
}
