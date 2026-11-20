/**
 * Class strings shared by the Host admin list screens: one control height (44px, a finger on a
 * front-desk tablet), one field, three buttons, two tags. Emerald is the only accent: at full
 * strength on the primary action, as pale tints on tags and the selected row.
 */
const FOCUS = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700";
const BUTTON = `inline-flex h-11 items-center justify-center whitespace-nowrap rounded-lg active:translate-y-px ${FOCUS}`;

export const LABEL = "flex flex-col gap-1 text-sm font-semibold text-slate-700";
export const FIELD = `h-11 w-full rounded-lg border border-slate-400 bg-white px-3 text-base font-normal text-slate-900 ${FOCUS}`;

export const BUTTON_PRIMARY = `${BUTTON} bg-emerald-800 px-5 font-semibold text-white hover:bg-emerald-900 disabled:cursor-not-allowed disabled:bg-slate-500`;
export const BUTTON_OUTLINE = `${BUTTON} border border-emerald-800 bg-white px-4 font-semibold text-emerald-900 hover:bg-emerald-50 disabled:cursor-not-allowed disabled:border-slate-400 disabled:text-slate-600`;
export const BUTTON_QUIET = `${BUTTON} border border-slate-400 px-4 text-slate-900 hover:bg-slate-100 disabled:opacity-60`;
export const BUTTON_TOGGLE_ON = `${BUTTON} bg-emerald-900 px-4 font-semibold text-white hover:bg-emerald-950`;
export const TEXT_ACTION = `inline-flex min-h-11 items-center rounded px-1 font-semibold text-emerald-800 underline underline-offset-4 hover:text-emerald-950 ${FOCUS}`;

export const BUTTON_DANGER_OUTLINE = `${BUTTON} border border-red-700 bg-white px-4 font-semibold text-red-800 hover:bg-red-50`;
export const BUTTON_DANGER = `${BUTTON} bg-red-800 px-4 font-semibold text-white hover:bg-red-900 disabled:opacity-60`;
/** A select or a short input that sizes to its content instead of filling the row. */
export const FIELD_INLINE = `h-11 rounded-lg border border-slate-400 bg-white px-3 text-base text-slate-900 ${FOCUS}`;

const TAG = "inline-block whitespace-nowrap rounded-md px-2 py-0.5 text-sm font-semibold";
export const TAG_OK = `${TAG} bg-emerald-100 text-emerald-900`;
export const TAG_WARN = `${TAG} bg-amber-100 text-amber-900`;
export const TAG_DANGER = `${TAG} bg-red-100 text-red-900`;
export const TAG_NEUTRAL = `${TAG} bg-slate-200 text-slate-800`;

/** List tables: a quiet sentence-case header, no band; rows separated by one rule. */
export const TH = "px-3 pb-2 text-left text-sm font-normal text-slate-600";
export const TD = "px-3 py-3 align-top";
/** A bordered white panel: forms and side blocks. */
export const PANEL = "rounded-lg border border-slate-300 bg-white p-4";
export const HINT = "text-sm text-slate-600";
