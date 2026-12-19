/**
 * @file useAfter.ts
 * @description True once some time has passed since a component appeared: Loading shows nothing for its first 300 ms.
 * Used by: ui/Empty (Loading).
 */
import { useEffect, useState } from 'react';

/** True once `ms` have passed since the component appeared. */
export function useAfter(ms: number): boolean {
  const [done, setDone] = useState(false);
  useEffect(() => {
    const timer = window.setTimeout(() => setDone(true), ms);
    return () => window.clearTimeout(timer);
  }, [ms]);
  return done;
}

