/**
 * @file toast.ts
 * @description Toasts: a short message with at most one action (usually Undo), shown by ToastHost. A toast waits
 * while the pointer or focus is on it (Undo stays reachable), a repeat of a toast still on screen counts up instead
 * of stacking, and an error stays longer, more so when its sentence is long. At most three at a time.
 * Used by: any screen that confirms an action.
 */
import { create } from 'zustand';

export interface Toast {
  id: number;
  message: string;
  action?: { label: string; run: () => void };
  tone?: 'info' | 'error';
  /** How many times this same toast was shown while on screen. */
  count: number;
  /** Its whole time on screen, for the countdown ring. */
  duration: number;
  /** When its time runs out (ms since epoch); null while paused. */
  endsAt: number | null;
  /** Time left while paused. */
  left: number;
}

interface ToastState {
  toasts: Toast[];
  show: (message: string, opts?: { action?: Toast['action']; tone?: Toast['tone'] }) => void;
  dismiss: (id: number) => void;
  pause: (id: number) => void;
  resume: (id: number) => void;
}

let next = 1;
const timers = new Map<number, number>();

/** 6 s, or for an error 9 s plus a second for every 60 characters, at most 16 s. */
export function toastDuration(message: string, tone?: Toast['tone']): number {
  if (tone !== 'error') return 6000;
  return Math.min(16000, 9000 + Math.floor(message.length / 60) * 1000);
}

export const useToasts = create<ToastState>((set, get) => {
  const arm = (id: number, ms: number) => {
    window.clearTimeout(timers.get(id));
    timers.set(id, window.setTimeout(() => get().dismiss(id), ms));
  };
  return {
    toasts: [],
    show: (message, opts) => {
      const duration = toastDuration(message, opts?.tone);
      const same = get().toasts.find((t) => t.message === message && t.tone === opts?.tone && !t.action && !opts?.action);
      if (same) {
        set({ toasts: get().toasts.map((t) => (t.id === same.id ? { ...t, count: t.count + 1, duration, endsAt: t.endsAt === null ? null : Date.now() + duration, left: duration } : t)) });
        if (same.endsAt !== null) arm(same.id, duration);
        return;
      }
      const id = next++;
      const kept = get().toasts.slice(-2);
      get().toasts.filter((t) => !kept.includes(t)).forEach((t) => window.clearTimeout(timers.get(t.id)));
      set({ toasts: [...kept, { id, message, ...opts, count: 1, duration, endsAt: Date.now() + duration, left: duration }] });
      arm(id, duration);
    },
    dismiss: (id) => {
      window.clearTimeout(timers.get(id));
      timers.delete(id);
      set({ toasts: get().toasts.filter((t) => t.id !== id) });
    },
    pause: (id) => {
      window.clearTimeout(timers.get(id));
      set({ toasts: get().toasts.map((t) => (t.id === id && t.endsAt !== null ? { ...t, left: Math.max(0, t.endsAt - Date.now()), endsAt: null } : t)) });
    },
    resume: (id) => {
      const t = get().toasts.find((x) => x.id === id);
      if (!t || t.endsAt !== null) return;
      const left = Math.max(1500, t.left);
      set({ toasts: get().toasts.map((x) => (x.id === id ? { ...x, endsAt: Date.now() + left } : x)) });
      arm(id, left);
    },
  };
});

/** Shorthand: toast(message) and toast.error(message). */
export const toast = Object.assign((message: string, action?: Toast['action']) => useToasts.getState().show(message, { action }), {
  error: (message: string) => useToasts.getState().show(message, { tone: 'error' }),
});
