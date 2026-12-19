/**
 * @file openReport.ts
 * @description Opening Report a problem in the player: pause, then show the 'report' panel (ReportSheet).
 * Used by: Controls.tsx (the flag), ReportSheet.tsx (ReportButton on the fault cards).
 */
import { usePlayback } from './context';
import { usePlayer } from './store';

/** Opens the report: pauses and shows the sheet. */
export function useOpenReport(): () => void {
  const ctl = usePlayback();
  return () => {
    ctl.pause();
    usePlayer.getState().setPanel('report');
  };
}

