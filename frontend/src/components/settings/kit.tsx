/**
 * @file kit.tsx
 * @description Reel's parts around Frameer's settings kit (`@frameer/settings`): the rows Reel needs that the kit makes
 * from its own parts (a secret that says Set or Not set and opens to a new one, a Test of a service that says what it
 * answered, a number saved a moment after its last change), a row's pill buttons, and the dialogs for whole things
 * (adding a person, editing an indexer or a profile, pairing a TV) on Frameer's Modal, with their labelled fields, a
 * chips input and a confirm.
 * Rules: choices save as they are made; typed text has Save (the kit's TextRow). A secret field never shows the stored
 * value. Dialogs have one Save. Every input has a label.
 * Used by: every settings section; Btn and Confirm also by Health, Logs and Activity.
 */
import { useId, useState, type ButtonHTMLAttributes, type FormEvent, type InputHTMLAttributes, type ReactNode } from 'react';
import { LineIcon, type LineName } from '@frameer/icons';
import { Modal, StatusWord } from '@frameer/components/ui';
import { FIELD, ROW_BUTTON, Row, SAVE_BUTTON, StepperRow } from '@frameer/settings';
import { messageOf } from '@/api/client';
import './settings.css';
import { useDebouncedNumber } from './store';
import { useUnsavedText } from './unsaved';

const cx = (...parts: Array<string | false | null | undefined>) => parts.filter(Boolean).join(' ');

// ── Rows ────────────────────────────────────────────────────────────────────

interface SecretRowProps {
  line?: LineName;
  label: string;
  hint?: ReactNode;
  isSet: boolean;
  /** Saves the new value ('' removes it); a thrown error keeps the row open and says why. */
  onSave: (value: string) => Promise<void>;
  /** Offer Remove (optional services); a required key is only ever replaced. */
  clearable?: boolean;
  /** "Required" instead of "Not set" when nothing works without it. */
  required?: boolean;
  testId?: string;
}

/**
 * A key or password: the row says Set, Not set or Required, and opens in place to a field that takes a new one with
 * Save (and Remove for an optional one). The stored value is never shown.
 */
export function SecretRow({ line = 'key', label, hint, isSet, onSave, clearable, required, testId }: SecretRowProps) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  useUnsavedText(`secret-${id}`, open && draft.trim() !== '');
  const run = async (value: string) => {
    setBusy(true);
    setProblem('');
    try {
      await onSave(value);
      setDraft('');
      setOpen(false);
    } catch (err) {
      setProblem(messageOf(err));
    } finally {
      setBusy(false);
    }
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (draft.trim()) void run(draft.trim());
  };
  const state = <StatusWord tone={isSet ? 'ok' : required ? 'bad' : 'quiet'}>{isSet ? 'Set' : required ? 'Required' : 'Not set'}</StatusWord>;
  return (
    <Row
      line={line}
      label={label}
      hint={hint}
      value={state}
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        setDraft('');
        setProblem('');
      }}
      testId={testId}
    >
      <form className="space-y-2" onSubmit={submit}>
        <label htmlFor={id} className="block text-[12.5px] font-medium text-[var(--ink-2)]">
          {isSet ? `New ${label.toLowerCase()}` : label}
        </label>
        <div className="flex items-center gap-2 max-sm:flex-col max-sm:items-stretch">
          <input
            id={id}
            type="password"
            className={`${FIELD} font-mono`}
            value={draft}
            placeholder={isSet ? 'Paste a new one to replace it' : 'Paste it here'}
            autoComplete="new-password"
            spellCheck={false}
            disabled={busy}
            aria-invalid={problem ? true : undefined}
            aria-describedby={problem ? `${id}-problem` : undefined}
            onChange={(e) => setDraft(e.target.value)}
          />
          <button type="submit" className={SAVE_BUTTON} disabled={busy || !draft.trim()}>
            {busy ? 'Saving…' : 'Save'}
          </button>
          {clearable && isSet ? (
            <button type="button" className={ROW_BUTTON} disabled={busy} onClick={() => void run('')}>
              Remove
            </button>
          ) : null}
        </div>
        {problem ? (
          <p id={`${id}-problem`} role="alert" className="text-[12.5px] text-[var(--hue-red-ink)]">
            {problem}
          </p>
        ) : null}
      </form>
    </Row>
  );
}

type TestResult = { ok: boolean; message: string } | null;

/**
 * A Test of a service as saved: the row's quiet Test button, and what the service answered under the row's name (a
 * polite live region). `run` returns the sentence for a success; a failure shows the server's sentence.
 */
export function TestRow({ line = 'checkcircle', label, hint, run, disabled, action = 'Test', testId }: { line?: LineName; label: string; hint?: ReactNode; run: () => Promise<string>; disabled?: boolean; action?: string; testId?: string }) {
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<TestResult>(null);
  const go = async () => {
    setBusy(true);
    setResult(null);
    try {
      setResult({ ok: true, message: await run() });
    } catch (err) {
      setResult({ ok: false, message: messageOf(err) });
    } finally {
      setBusy(false);
    }
  };
  return (
    <Row
      line={line}
      label={label}
      testId={testId}
      hint={
        <span role="status" aria-live="polite" className="whitespace-normal">
          {result ? <StatusWord tone={result.ok ? 'ok' : 'bad'}>{result.message}</StatusWord> : hint}
        </span>
      }
      control={
        <button type="button" className={ROW_BUTTON} disabled={disabled || busy} onClick={() => void go()}>
          {busy ? 'Testing…' : action}
        </button>
      }
    />
  );
}

/** A whole number in a range (the kit's stepper, typed or stepped), saved a moment after the last change. */
export function NumberRow({ line, label, hint, value, min, max, step = 1, unit, onCommit, testId }: { line?: LineName; label: string; hint?: ReactNode; value: number; min: number; max: number; step?: number; unit?: string; onCommit: (value: number) => void; testId?: string }) {
  const [shown, set] = useDebouncedNumber(value, onCommit);
  return <StepperRow line={line} label={label} hint={hint} value={shown} min={min} max={max} step={step} unit={unit} onChange={set} testId={testId} />;
}

/** A row's pill buttons side by side (Edit, Make default, Remove), under the name on a phone. */
export function RowButtons({ children }: { children: ReactNode }) {
  return <span className="flex flex-none flex-wrap items-center justify-end gap-1.5 max-sm:justify-start">{children}</span>;
}

/** A row's quiet pill button (the kit's ROW_BUTTON); `danger` puts its words in the red ink. */
export function RowButton({ children, danger, busy, className, type = 'button', ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { danger?: boolean; busy?: boolean }) {
  return (
    <button type={type} className={cx(ROW_BUTTON, danger && 'text-[var(--hue-red-ink)]', className)} aria-busy={busy || undefined} {...rest} disabled={rest.disabled || busy}>
      {children}
    </button>
  );
}

/** A small word beside a name (Default, Owner, You): neutral, never a colour alone. */
export function Tag({ children }: { children: ReactNode }) {
  return <span className="ml-1.5 inline-block rounded-full bg-[var(--paper-3)] px-1.5 align-[1px] text-[11px] font-semibold text-[var(--ink-2)]">{children}</span>;
}

// ── Buttons ─────────────────────────────────────────────────────────────────

interface BtnProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'> {
  children: ReactNode;
  variant?: 'default' | 'primary' | 'danger' | 'quiet';
  icon?: LineName;
  busy?: boolean;
}

/** A button in a dialog, Health or Logs. */
export function Btn({ children, variant = 'default', icon, busy, disabled, className, type = 'button', ...rest }: BtnProps) {
  return (
    <button type={type} className={cx('reel-st-btn', variant !== 'default' && variant, className)} disabled={disabled || busy} aria-busy={busy || undefined} {...rest}>
      {icon ? <LineIcon name={icon} size={15} inherit /> : null}
      {children}
    </button>
  );
}

// ── Dialog fields ───────────────────────────────────────────────────────────

interface FieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'id'> {
  label: string;
  hint?: ReactNode;
  mono?: boolean;
}

/** A labelled input stacked under its label, for dialogs and forms (the kit's field). */
export function Field({ label, hint, mono, className, ...rest }: FieldProps) {
  const id = useId();
  const hintId = useId();
  return (
    <div className="reel-st-field">
      <label htmlFor={id}>{label}</label>
      <input id={id} className={cx(FIELD, mono && 'font-mono text-[13px]', className)} aria-describedby={hint ? hintId : undefined} spellCheck={false} {...rest} />
      {hint ? (
        <small id={hintId} className="reel-st-hint">
          {hint}
        </small>
      ) : null}
    </div>
  );
}

/**
 * Words as chips: Enter or a comma adds what is typed, a chip's × removes it, Backspace in an empty field removes the
 * last. Used for required and blocked words.
 */
export function ChipsInput({ label, hint, values, onChange, placeholder }: { label: string; hint?: ReactNode; values: string[]; onChange: (v: string[]) => void; placeholder?: string }) {
  const id = useId();
  const [draft, setDraft] = useState('');
  const add = () => {
    const words = draft
      .split(',')
      .map((w) => w.trim())
      .filter((w) => w && !values.includes(w));
    if (words.length) onChange([...values, ...words]);
    setDraft('');
  };
  return (
    <div className="reel-st-field">
      <label htmlFor={id}>{label}</label>
      <div className="reel-st-chips">
        {values.map((v) => (
          <span key={v} className="reel-st-chip">
            {v}
            <button type="button" aria-label={`Remove ${v}`} onClick={() => onChange(values.filter((x) => x !== v))}>
              <LineIcon name="close" size={12} inherit />
            </button>
          </span>
        ))}
        <input
          id={id}
          value={draft}
          placeholder={values.length ? '' : placeholder}
          spellCheck={false}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={add}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ',') {
              e.preventDefault();
              add();
            } else if (e.key === 'Backspace' && !draft && values.length) {
              onChange(values.slice(0, -1));
            }
          }}
        />
      </div>
      {hint ? <small className="reel-st-hint">{hint}</small> : null}
    </div>
  );
}

/** A form's error, read out when it appears. */
export function FormError({ children }: { children: ReactNode }) {
  if (!children) return null;
  return (
    <p className="reel-st-error" role="alert">
      {children}
    </p>
  );
}

// ── Dialogs ─────────────────────────────────────────────────────────────────

interface DialogProps {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer: ReactNode;
  size?: 'sm' | 'md' | 'lg' | 'xl' | '2xl';
  /** Above another dialog (a confirm asked from inside one). */
  zIndex?: number;
}

/** A titled dialog (Frameer's Modal: Escape, focus kept inside, full screen on a phone). */
export function Dialog({ open, title, onClose, children, footer, size = 'md', zIndex }: DialogProps) {
  return (
    <Modal isOpen={open} onClose={onClose} title={title} titleStyle="heading" size={size} footer={footer} zIndex={zIndex}>
      <div className="reel-st-dialog">{children}</div>
    </Modal>
  );
}

interface ConfirmProps {
  open: boolean;
  title: string;
  children: ReactNode;
  confirmLabel: string;
  onConfirm: () => Promise<void> | void;
  onClose: () => void;
}

/** Asks before something that cannot be undone (removing a person, an indexer, a profile). Shows the server's refusal. */
export function Confirm({ open, title, children, confirmLabel, onConfirm, onClose }: ConfirmProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const close = () => {
    setError('');
    onClose();
  };
  const go = async () => {
    setBusy(true);
    setError('');
    try {
      await onConfirm();
      close();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Dialog
      open={open}
      title={title}
      onClose={close}
      size="sm"
      zIndex={270}
      footer={
        <>
          <Btn onClick={close}>Cancel</Btn>
          <Btn variant="danger" busy={busy} onClick={() => void go()}>
            {confirmLabel}
          </Btn>
        </>
      }
    >
      <div className="reel-st-confirm">{children}</div>
      <FormError>{error}</FormError>
    </Dialog>
  );
}
