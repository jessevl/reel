/**
 * @file context.ts
 * @description Hands the screen's Playback controller to the player components, and the device name progress is
 * saved with. Rules: the device name is made once from the browser ("Chrome on Mac") and kept in localStorage
 * (KEYS.device), so a household's devices keep stable names in "Continue on…".
 * Used by: PlayerScreen.tsx (provider) and the player components (usePlayback).
 */
import { createContext, useContext } from 'react';
import { KEYS } from '@/lib/storage-keys';
import type { Playback } from './controller';
import { deviceName } from './model';

export const PlaybackContext = createContext<Playback | null>(null);

export function usePlayback(): Playback {
  const ctl = useContext(PlaybackContext);
  if (!ctl) throw new Error('usePlayback is used outside the player.');
  return ctl;
}

export function deviceLabel(): string {
  try {
    const saved = localStorage.getItem(KEYS.device);
    if (saved) return saved;
    const name = deviceName(navigator.userAgent, navigator.maxTouchPoints ?? 0);
    localStorage.setItem(KEYS.device, name);
    return name;
  } catch {
    return deviceName(navigator.userAgent, navigator.maxTouchPoints ?? 0);
  }
}
