/**
 * @file BackButton.tsx
 * @description The round Back button over a title's or person's picture on a phone: back in the browser's history
 * when there is some, else to the page's parent.
 * Used by: OutsideTitle, PersonScreen.
 */
import { useRouter } from '@tanstack/react-router';
import { LineIcon } from '@frameer/icons';

export function BackButton({ label, href }: { label: string; href: string }) {
  const router = useRouter();
  return (
    <button
      type="button"
      className="ti-back"
      aria-label={`Back to ${label}`}
      onClick={() => (router.history.canGoBack() ? router.history.back() : void router.navigate({ to: href }))}
    >
      <LineIcon name="chevronleft" size={20} inherit />
    </button>
  );
}
