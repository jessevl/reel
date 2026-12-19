/**
 * @file controls.tsx
 * @description The small controls the title page repeats: a button that opens a Frameer menu (a sheet on a phone),
 * and a confirm dialog for the few actions that cannot be undone (removing a title, deleting a file). Everything else
 * takes effect at once, as the suite's rule says.
 * Used by: TitleHero, Seasons, EpisodeRow, FilmFiles, TitleScreen.
 */
import { useState, type ReactNode } from 'react';
import { Button, Modal, useContextMenu, type ContextMenuItem } from '@frameer/components';

interface MenuButtonProps {
  /** Read each time the menu draws, so checks follow the page's state. */
  items: () => ContextMenuItem[];
  /** The menu's accessible name ("Actions for S4 E5"). */
  label: string;
  /** The button's accessible name when its content is only an icon. */
  ariaLabel?: string;
  className?: string;
  title?: string;
  children: ReactNode;
}

export function MenuButton({ items, label, ariaLabel, className, title, children }: MenuButtonProps) {
  const menu = useContextMenu(items, { label });
  return (
    <>
      <button
        type="button"
        className={className}
        title={title}
        aria-label={ariaLabel}
        aria-haspopup="menu"
        aria-expanded={menu.isOpen}
        onClick={(e) => (menu.isOpen ? menu.close() : menu.open(e.currentTarget))}
      >
        {children}
      </button>
      {menu.menu}
    </>
  );
}

interface ConfirmProps {
  open: boolean;
  title: string;
  /** The action's word on the button ("Remove", "Delete file"). */
  action: string;
  onCancel: () => void;
  /** May be async: the button waits and the dialog stays until it settles. */
  onConfirm: () => Promise<void> | void;
  children?: ReactNode;
}

export function ConfirmDialog({ open, title, action, onCancel, onConfirm, children }: ConfirmProps) {
  const [busy, setBusy] = useState(false);
  const confirm = async () => {
    setBusy(true);
    try {
      await onConfirm();
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      isOpen={open}
      onClose={busy ? () => undefined : onCancel}
      title={title}
      titleStyle="heading"
      size="sm"
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={onCancel} disabled={busy}>
            Cancel
          </Button>
          <Button variant="danger" size="sm" onClick={() => void confirm()} disabled={busy}>
            {busy ? 'Working…' : action}
          </Button>
        </>
      }
    >
      <div className="grid gap-3 pb-2 text-[14px] leading-relaxed text-[var(--ink-2)]">{children}</div>
    </Modal>
  );
}
