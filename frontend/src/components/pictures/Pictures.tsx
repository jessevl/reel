/**
 * @file Pictures.tsx
 * @description The canvases of Reel's clay pictures, loaded as one lazy chunk (LazyPictures): the empty-state scenes
 * and the sign-in art's floating things. Both are drawn through
 * Frameer's ClayCanvas, so they follow the theme, pause off screen and keep still with reduced motion.
 * Used by: LazyPictures.tsx.
 */
import { useCallback } from 'react';
import { ClayCanvas, type ClayDraw } from '@frameer/clay';
import { emptyPicture, type EmptyScene } from './emptyScenes';
import { floatingThing, type FloatingThing } from './floatingThings';

const hourNow = () => {
  const d = new Date();
  return d.getHours() + d.getMinutes() / 60;
};

/** Lays a cached drawing (device pixels) onto the canvas as it is. */
function blit(ctx: CanvasRenderingContext2D, canvas: HTMLCanvasElement): void {
  ctx.save();
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.drawImage(canvas, 0, 0);
  ctx.restore();
}

/** An empty or error state's small scene. */
export function EmptyCanvas({ scene }: { scene: EmptyScene }) {
  const draw = useCallback<ClayDraw>(
    (ctx, f) => {
      const dpr = ctx.canvas.width / f.w;
      blit(ctx, emptyPicture(f.w, f.h, dpr, f.pal, scene, hourNow()));
    },
    [scene],
  );
  return <ClayCanvas draw={draw} />;
}

/** One of the sign-in art's floating things. */
export function FloatingThingCanvas({ thing }: { thing: FloatingThing }) {
  const draw = useCallback<ClayDraw>(
    (ctx, f) => {
      const dpr = ctx.canvas.width / f.w;
      blit(ctx, floatingThing(f.w, f.h, dpr, f.pal, thing));
    },
    [thing],
  );
  return <ClayCanvas draw={draw} />;
}
