/**
 * @file SignInArt.tsx
 * @description The art beside the signed-out screens: the Reel mark tile (AuthMarkTile, white card in a coral square) in the middle of Frameer's coral field,
 * its reel turning on its own, with clay things drifting around it (a popcorn bucket, a film reel, two film cases, a
 * steaming mug and a remote). Each thing rises and settles on its own beat with a soft shadow under it that tightens
 * as it rises; all of it keeps still with reduced motion (sign-in-art.css). Decoration: AuthArt hides it from
 * assistive technology and from screens under 1024 px.
 * Used by: SignIn, Claim.
 */
import type { CSSProperties } from 'react';
import { AuthArt } from '@frameer/shell';
import { AuthMarkTile } from '@frameer/shell/AuthParts';
import { FloatingThingPicture, type FloatingThing } from '@/components/pictures/LazyPictures';
import './sign-in-art.css';

interface Floater {
  thing: FloatingThing;
  /** Centre of the thing in the art's box, in percent. */
  x: number;
  y: number;
  /** Width in percent of the box. */
  w: number;
  /** Resting tilt in degrees, beat length in seconds, and how far into the beat it starts. */
  tilt: number;
  beat: number;
  delay: number;
}

const FLOATERS: readonly Floater[] = [
  { thing: 'popcorn', x: 18, y: 22, w: 18, tilt: -8, beat: 6.4, delay: 0 },
  { thing: 'reel', x: 81, y: 18, w: 18, tilt: 10, beat: 7.6, delay: -2.1 },
  { thing: 'case', x: 14, y: 68, w: 16, tilt: -14, beat: 8.2, delay: -4.3 },
  { thing: 'mug', x: 85, y: 64, w: 15, tilt: 7, beat: 5.8, delay: -1.2 },
  { thing: 'remote', x: 38, y: 87, w: 17, tilt: -18, beat: 6.9, delay: -3.4 },
  { thing: 'case-blue', x: 66, y: 84, w: 13, tilt: 12, beat: 7.2, delay: -5.6 },
];

export function SignInArt({ caption }: { caption: string }) {
  return (
    <AuthArt caption={caption}>
      <div className="sa-box">
        {FLOATERS.map((f) => {
          const style = { left: `${f.x}%`, top: `${f.y}%`, width: `${f.w}%`, '--sa-tilt': `${f.tilt}deg`, '--sa-beat': `${f.beat}s`, '--sa-delay': `${f.delay}s` } as CSSProperties;
          return (
            <div key={f.thing} className="sa-thing" style={style}>
              <span className="sa-shadow" />
              <FloatingThingPicture thing={f.thing} className="sa-pic" />
            </div>
          );
        })}
        <div className="sa-mark">
          <span className="sa-shadow" />
          <div className="sa-mark-body">
            <AuthMarkTile app="reel" />
          </div>
        </div>
      </div>
    </AuthArt>
  );
}
