/**
 * @file UnsavedTextGuard.tsx
 * @description The router blocker of Settings: while any field holds typed text not saved yet (unsaved.ts), leaving the
 * page asks "Leave without saving?" (Keep editing, Leave), and a reload or a closed tab asks the browser's way.
 * Used by: SettingsScreen.
 */
import { useBlocker } from '@tanstack/react-router';
import { Btn, Dialog } from './kit';
import { anyUnsavedText, useUnsavedStore } from './unsaved';

export function UnsavedTextGuard() {
  const { proceed, reset, status } = useBlocker({ shouldBlockFn: anyUnsavedText, enableBeforeUnload: anyUnsavedText, withResolver: true });
  const leave = () => {
    useUnsavedStore.setState({ dirty: {} });
    proceed?.();
  };
  return (
    <Dialog
      open={status === 'blocked'}
      title="Leave without saving?"
      onClose={() => reset?.()}
      size="sm"
      footer={
        <>
          <Btn onClick={() => reset?.()}>Keep editing</Btn>
          <Btn variant="danger" onClick={leave}>
            Leave
          </Btn>
        </>
      }
    >
      <p className="reel-st-confirm m-0">What you typed is not saved yet.</p>
    </Dialog>
  );
}
