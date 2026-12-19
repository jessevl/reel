/**
 * @file ToastHost.tsx
 * @description Shows the toasts: a dark pill at the bottom with the message, a count when it repeated, and at most one
 * action with a small ring that shows the time left to use it. The pointer or focus on a toast pauses it.
 * Used by: routes/__root.
 */
import { useToasts, type Toast } from '@/stores/toast';

function Ring({ t }: { t: Toast }) {
  const style = t.endsAt === null ? { animationPlayState: 'paused' as const } : undefined;
  return (
    <svg className="reel-toast-ring" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true">
      <circle cx="9" cy="9" r="7" className="track" />
      <circle cx="9" cy="9" r="7" className="left" style={{ ...style, animationDuration: `${t.duration}ms` }} />
    </svg>
  );
}

export function ToastHost() {
  const { toasts, dismiss, pause, resume } = useToasts();
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-[calc(92px+env(safe-area-inset-bottom))] z-[600] flex flex-col items-center gap-2 md:bottom-6" aria-live="polite">
      {toasts.map((t) => (
        <div
          key={t.id}
          className={`reel-toast pointer-events-auto${t.tone === 'error' ? ' error' : ''}`}
          onPointerEnter={() => pause(t.id)}
          onPointerLeave={() => resume(t.id)}
          onFocus={() => pause(t.id)}
          onBlur={() => resume(t.id)}
        >
          <span>{t.message}</span>
          {t.count > 1 && <span className="reel-toast-count" aria-label={`${t.count} times`}>×{t.count}</span>}
          {t.action && (
            <>
              <button
                type="button"
                className="reel-toast-action"
                onClick={() => {
                  t.action?.run();
                  dismiss(t.id);
                }}
              >
                {t.action.label}
              </button>
              <Ring key={`${t.id}-${t.count}`} t={t} />
            </>
          )}
        </div>
      ))}
    </div>
  );
}
