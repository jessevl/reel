/**
 * @file LazyPictures.tsx
 * @description Reel's clay pictures for screens to place: each is a sized box (Frameer's PictureBox) that loads the
 * canvases and the drawing code as one lazy chunk and shows nothing until then, so layouts never jump. The pictures
 * are decoration, hidden from assistive technology; what they show is said in the text beside them.
 * Used by: ui/Empty (EmptyPicture), the sign-in art (FloatingThingPicture).
 */
import { lazy } from 'react';
import { PictureBox } from '@frameer/clay/PictureBox';
import type { EmptyScene } from './emptyScenes';
import type { FloatingThing } from './floatingThings';

export type { EmptyScene, FloatingThing };

const load = () => import('./Pictures');
const EmptyLazy = lazy(() => load().then((m) => ({ default: m.EmptyCanvas })));
const FloatingLazy = lazy(() => load().then((m) => ({ default: m.FloatingThingCanvas })));

/** The small scene of an empty or error state, about 200 by 130. */
export function EmptyPicture({ scene, className }: { scene: EmptyScene; className?: string }) {
  return (
    <PictureBox className={`block ${className ?? ''}`}>
      <EmptyLazy scene={scene} />
    </PictureBox>
  );
}

/** One clay thing with nothing under it, for the sign-in art. */
export function FloatingThingPicture({ thing, className }: { thing: FloatingThing; className?: string }) {
  return (
    <PictureBox className={`block ${className ?? ''}`}>
      <FloatingLazy thing={thing} />
    </PictureBox>
  );
}
