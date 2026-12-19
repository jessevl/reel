/**
 * @file ServerChip.tsx
 * @description The chip under the brand on the signed-out screens, as in the other suite apps: the host's name, whether Reel answered and its version ("reel.home · online · v0.6", "reel.home · checking…", "reel.home · offline"; Frameer's serverStatusLine).
 * Used by: SignIn.
 */
import { useEffect, useState } from 'react';
import { ServerStatusChip } from '@frameer/shell';
import { serverStatusLine } from '@frameer/shell/AuthParts';
import { serverVersion } from '@/api/serverHealth';

export function ServerChip() {
  // undefined while asking, null when Reel did not answer.
  const [version, setVersion] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    let live = true;
    void serverVersion().then((v) => live && setVersion(v));
    return () => {
      live = false;
    };
  }, []);
  const line = serverStatusLine({ name: window.location.hostname, version: version ?? '', loading: version === undefined, failed: version === null });
  return <ServerStatusChip online={line.online}>{line.text}</ServerStatusChip>;
}
