/**
 * The 14-night window header: the period the ledger below is showing, with its two steps either
 * side. One row above the list, so paging is not a pair of buttons wedged between the nights and
 * the rooms. Icon-only controls carry their name in aria-label.
 */
import { formatDayMonth } from "@villasync/vi-format";

interface Props {
  first: string;
  last: string;
  canGoBack: boolean;
  onShift: (days: number) => void;
  nights: number;
}

export function NightWindowNav({ first, last, canGoBack, onShift, nights }: Props) {
  return (
    <div className="ctv-window">
      <button type="button" className="ctv-window-step" aria-label={`${nights} đêm trước`} disabled={!canGoBack} onClick={() => onShift(-nights)}>
        ‹
      </button>
      <h2 className="ctv-window-period">
        {formatDayMonth(first)} → {formatDayMonth(last)}
      </h2>
      <button type="button" className="ctv-window-step" aria-label={`${nights} đêm sau`} onClick={() => onShift(nights)}>
        ›
      </button>
    </div>
  );
}
