/**
 * Dates. The API speaks in team-local "YYYY-MM-DD" strings and UTC instants.
 * Day strings are handled as UTC midnights so no timezone can shift them.
 * Persian UI uses the Solar Hijri (Jalali) calendar through Intl; no calendar library needed.
 */
export type Locale = "fa" | "en";

const DAY = 86_400_000;

export function parseDay(d: string): Date {
  const [y, m, dd] = d.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, dd));
}

export function formatDay(d: Date): string {
  return d.toISOString().slice(0, 10);
}

export function addDays(d: string, n: number): string {
  return formatDay(new Date(parseDay(d).getTime() + n * DAY));
}

export function daysBetween(from: string, to: string): number {
  return Math.round((parseDay(to).getTime() - parseDay(from).getTime()) / DAY);
}

/** 0 = Sunday ... 6 = Saturday (same numbering as the team schedule). */
export function weekday(d: string): number {
  return parseDay(d).getUTCDay();
}

/** Saturday on or before the date: the team week used by weekly reports. */
export function weekStart(d: string): string {
  return addDays(d, -((weekday(d) + 1) % 7));
}

const intlTag = (l: Locale) => (l === "fa" ? "fa-IR-u-ca-persian-nu-arabext" : "en-GB");
const cache = new Map<string, Intl.DateTimeFormat>();
function fmt(l: Locale, o: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = l + JSON.stringify(o);
  let f = cache.get(key);
  if (!f) {
    f = new Intl.DateTimeFormat(intlTag(l), o);
    cache.set(key, f);
  }
  return f;
}

/** "شنبه ۱ آذر" / "Sat 22 Nov" */
export function dayLabel(d: string, l: Locale, opts: { weekday?: boolean; year?: boolean } = {}) {
  // composed by hand: Intl joins Persian parts with a Latin comma, which breaks bidi order
  const date = fmt(l, { timeZone: "UTC", day: "numeric", month: "long", year: opts.year ? "numeric" : undefined }).format(parseDay(d));
  if (!opts.weekday) return date;
  const wd = fmt(l, { timeZone: "UTC", weekday: "long" }).format(parseDay(d));
  return l === "fa" ? `${wd} ${date}` : `${wd}, ${date}`;
}

export function shortDay(d: string, l: Locale) {
  return fmt(l, { timeZone: "UTC", day: "numeric", month: "short" }).format(parseDay(d));
}

export function weekdayShort(d: string, l: Locale) {
  return fmt(l, { timeZone: "UTC", weekday: l === "fa" ? "narrow" : "short" }).format(parseDay(d));
}

export function weekdayName(n: number, l: Locale) {
  // 2023-01-01 was a Sunday
  return fmt(l, { timeZone: "UTC", weekday: "long" }).format(new Date(Date.UTC(2023, 0, 1 + n)));
}

/** Time of an instant in the team timezone: "۱۰:۳۰" */
export function timeLabel(iso: string, l: Locale, timeZone: string) {
  return fmt(l, { timeZone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" }).format(new Date(iso));
}

/** "10:30" (schedule string) in the locale's digits */
export function clockLabel(hhmm: string, l: Locale) {
  return l === "fa" ? toPersianDigits(hhmm) : hhmm;
}

export function toPersianDigits(s: string) {
  return s.replace(/\d/g, (c) => "۰۱۲۳۴۵۶۷۸۹"[Number(c)]);
}

// ---- month grid in the locale's calendar

interface CalParts {
  year: number;
  month: number;
  day: number;
}

function parts(d: string, l: Locale): CalParts {
  const f = new Intl.DateTimeFormat(l === "fa" ? "fa-IR-u-ca-persian-nu-latn" : "en-GB-u-ca-gregory-nu-latn", {
    timeZone: "UTC",
    year: "numeric",
    month: "numeric",
    day: "numeric",
  });
  const p = Object.fromEntries(f.formatToParts(parseDay(d)).map((x) => [x.type, x.value]));
  return { year: parseInt(p.year, 10), month: parseInt(p.month, 10), day: parseInt(p.day, 10) };
}

export function dayOfMonth(d: string, l: Locale) {
  return parts(d, l).day;
}

/** First day of the calendar month containing d. */
export function monthStart(d: string, l: Locale): string {
  return addDays(d, 1 - parts(d, l).day);
}

/** All days of the month containing d. */
export function monthDays(d: string, l: Locale): string[] {
  const start = monthStart(d, l);
  const m = parts(start, l).month;
  const out: string[] = [];
  for (let cur = start; parts(cur, l).month === m; cur = addDays(cur, 1)) out.push(cur);
  return out;
}

export function monthLabel(d: string, l: Locale) {
  return fmt(l, { timeZone: "UTC", month: "long", year: "numeric" }).format(parseDay(d));
}

export function shiftMonth(d: string, l: Locale, n: number): string {
  let cur = monthStart(d, l);
  if (n > 0) for (let i = 0; i < n; i++) cur = addDays(cur, monthDays(cur, l).length);
  else for (let i = 0; i < -n; i++) cur = monthStart(addDays(cur, -1), l);
  return cur;
}
