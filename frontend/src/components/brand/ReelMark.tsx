/**
 * @file ReelMark.tsx
 * @description The Reel mark in the UI (docs/design/mark.md), as Yard's YardMark and drawn by Frameer's suiteMark: the card is a cinema ticket with a solid play mark and its tear line, with a second ticket fanned behind it in the glass drawing (from 48 px); smaller it is the flat white ticket with a coral edge. Inside a link or button that is hovered or focused the mark lifts and the play mark nudges; with `spinning` (the sign-in art) the play mark pulses on its own, slowly (reel-mark.css, Frameer's suite-mark.css).
 * Used by: the rail, the phone header, the sign-in and claim screens.
 */
import { useId, useMemo } from 'react';
import { suiteMarkSvg, suiteVariantForSize } from '@frameer/icons/suiteMark';
import './reel-mark.css';

export function ReelMark({ size = 38, label = '', spinning = false }: { size?: number; label?: string; spinning?: boolean }) {
  const prefix = `rm${useId().replace(/[^a-zA-Z0-9]/g, '')}`;
  const svg = useMemo(() => suiteMarkSvg('reel', suiteVariantForSize(size), prefix, { size, label }), [size, prefix, label]);
  return <span className="reel-mark" data-spinning={spinning || undefined} style={{ width: size, height: size }} dangerouslySetInnerHTML={{ __html: svg }} />;
}
