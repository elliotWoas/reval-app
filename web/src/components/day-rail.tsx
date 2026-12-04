import type { Schedule, Window } from "@/api/types";
import { clockLabel, timeLabel } from "@/lib/dates";
import { useI18n, type Key } from "@/i18n";
import { cn } from "@/lib/utils";

const toMin = (hhmm: string) => {
  const [h, m] = hhmm.split(":").map(Number);
  return h * 60 + m;
};

interface Mark {
  at: number;
  label?: Key;
  time: string;
  major: boolean;
}

/**
 * The team's day as one line: morning, plan deadline, check-ins, evening report, summary,
 * with a marker for now. It flows with the reading direction (right to left in Persian).
 */
export function DayRail({ schedule, window, now, timezone }: { schedule: Schedule; window: Window; now: string; timezone: string }) {
  const { t, locale } = useI18n();
  const marks: Mark[] = [
    { at: toMin(schedule.morning), label: "rail.morning", time: schedule.morning, major: true },
    { at: toMin(schedule.deadline), label: "rail.deadline", time: schedule.deadline, major: true },
    ...schedule.checkins.map((c) => ({ at: toMin(c), time: c, major: false })),
    { at: toMin(schedule.evening), label: "rail.evening", time: schedule.evening, major: true },
    { at: toMin(schedule.summary), label: "rail.summary", time: schedule.summary, major: true },
  ];
  const start = marks[0].at - 30;
  const end = marks[marks.length - 1].at + 30;
  const pos = (m: number) => Math.max(0, Math.min(100, ((m - start) / (end - start)) * 100));

  const active = window.phase !== "off" && window.phase !== "leave";
  const nowMin = toMin(timeLabel(now, "en", timezone));
  const dayOver = window.phase === "late_report" || window.phase === "closed";
  const nowPct = dayOver ? 100 : pos(nowMin);
  const next = active && !dayOver ? marks.find((m) => m.at > nowMin && m.label) : undefined;

  // time labels by importance, dropping any that would collide with one already shown
  const labelled: Mark[] = [];
  for (const key of ["rail.deadline", "rail.evening", "rail.morning", "rail.summary"] as Key[]) {
    const m = marks.find((x) => x.label === key)!;
    const p = pos(m.at);
    if (p > 6 && p < 94 && labelled.every((o) => Math.abs(pos(o.at) - p) >= 13)) labelled.push(m);
  }

  return (
    <div className={cn("rounded-2xl border bg-surface px-4 pt-4 pb-3", !active && "opacity-60")}>
      <div className="relative h-9" aria-hidden>
        <div className="absolute inset-x-0 top-[13px] h-[3px] rounded-full bg-surface-2" />
        {active && (
          <div className="absolute top-[13px] h-[3px] rounded-full bg-accent/70" style={{ insetInlineStart: 0, width: `${nowPct}%` }} />
        )}
        {marks.map((m, i) => {
          const passed = active && (dayOver || m.at <= nowMin);
          return (
            <span
              key={i}
              className={cn(
                "absolute top-[14.5px] -translate-y-1/2 rounded-full ltr:-translate-x-1/2 rtl:translate-x-1/2",
                m.major ? "size-[11px] border-2" : "size-[7px]",
                m.major ? (passed ? "border-accent bg-accent" : "border-input bg-surface") : passed ? "bg-accent/70" : "bg-input",
              )}
              style={{ insetInlineStart: `${pos(m.at)}%` }}
            />
          );
        })}
        {active && !dayOver && (
          <span
            className="absolute top-0 flex flex-col items-center ltr:-translate-x-1/2 rtl:translate-x-1/2"
            style={{ insetInlineStart: `${nowPct}%` }}
          >
            <span className="h-[29px] w-[2px] rounded-full bg-foreground" />
          </span>
        )}
      </div>
      <div className="relative mt-0.5 h-5 text-[11px] text-faint tabular" aria-hidden>
        {labelled.map((m) => (
          <span
            key={m.at}
            className="absolute whitespace-nowrap ltr:-translate-x-1/2 rtl:translate-x-1/2"
            style={{ insetInlineStart: `${pos(m.at)}%` }}
          >
            {clockLabel(m.time, locale)}
          </span>
        ))}
      </div>
      {next?.label ? (
        <p className="mt-1.5 text-[12px] text-muted-foreground">
          <span className="text-faint">{t("rail.next")}:</span> {t(next.label)}{" "}
          <span className="tabular">{clockLabel(next.time, locale)}</span>
        </p>
      ) : null}
    </div>
  );
}
