/**
 * @file unsaved.ts
 * @description Typed text not saved yet asks before Settings is left: a small store of the open fields with changed
 * text, and Frameer's settings kit hook bound to it (`useUnsavedText(key, dirty)`), which the kit's TextRow and Reel's
 * SecretRow, password and address rows call. UnsavedTextGuard asks while any field holds unsaved text.
 * Used by: UnsavedTextGuard, kit.tsx and the sections.
 */
import { create } from 'zustand';
import { createUnsavedText } from '@frameer/settings';

interface UnsavedState {
  dirty: Record<string, boolean>;
  setDirty: (key: string, dirty: boolean) => void;
  clearDirty: (key: string) => void;
}

export const useUnsavedStore = create<UnsavedState>((set) => ({
  dirty: {},
  setDirty: (key, dirty) => set((s) => (s.dirty[key] === dirty ? s : { dirty: { ...s.dirty, [key]: dirty } })),
  clearDirty: (key) =>
    set((s) => {
      if (!(key in s.dirty)) return s;
      const dirty = { ...s.dirty };
      delete dirty[key];
      return { dirty };
    }),
}));

/** Whether any field holds typed text not saved yet. */
export const anyUnsavedText = () => Object.values(useUnsavedStore.getState().dirty).some(Boolean);

/** The hook the kit's text rows call: holds the guard while `dirty`. */
export const useUnsavedText = createUnsavedText(() => useUnsavedStore.getState());
