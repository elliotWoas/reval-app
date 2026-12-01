import { useMemo, useState } from "react";
import { ChevronLeft, ChevronRight, Palmtree } from "lucide-react";
import { useHistory } from "@/api/hooks";
import type { Day } from "@/api/types";
import { useTeam } from "@/app/team";
import { Legend, OutcomeBar } from "@/components/charts";
import { PageHeader } from "@/components/page";
import { ErrorState } from "@/components/states";
import { Pill } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Group, Section } from "@/components/ui/group";
import { Skeleton } from "@/components/ui/skeleton";
import { TaskRow } from "@/features/today/task-row";
import { useI18n } from "@/i18n";
import { dayLabel, dayOfMonth, monthDays, monthLabel, shiftMonth, weekday, weekdayShort, addDays } from "@/lib/dates";
import { cn } from "@/lib/utils";

/** Columns start on Saturday, the team week. */
const column = (d: string) => (weekday(d) + 1) % 7;

export function HistoryPage() {
  const { t, locale } = useI18n();
  const { team } = useTeam();
  const [anchor, setAnchor] = useState(team.today);
  const [selected, setSelected] = useState(team.today);
  const days = useMemo(() => monthDays(anchor, locale), [anchor, locale]);
  const q = useHistory(team.id, days[0], days[days.length - 1]);
  const byDate = useMemo(() => new Map((q.data?.days ?? []).map((d) => [d.date, d])), [q.data]);
  const atCurrentMonth = days.includes(team.today);
  const Prev = locale === "fa" ? ChevronRight : ChevronLeft;
  const Next = locale === "fa" ? ChevronLeft : ChevronRight;
  const go = (n: number) => {
    const next = shiftMonth(anchor, locale, n);
    setAnchor(next);
    const md = monthDays(next, locale);
    setSelected(md.includes(team.today) ? team.today : md[md.length - 1] < team.today ? md[md.length - 1] : md[0]);
  };
  const header = Array.from({ length: 7 }, (_, i) => addDays("2023-01-07", i)); // a Saturday

  return (
    <>
      <PageHeader title={t("history.title")} />
      <div className="rounded-2xl border bg-surface p-3">
        <div className="mb-2 flex items-center justify-between">
          <Button size="icon" variant="ghost" onClick={() => go(-1)} aria-label={t("history.prev")}>
            <Prev />
          </Button>
          <p className="text-[15px] font-semibold">{monthLabel(anchor, locale)}</p>
          <Button size="icon" variant="ghost" onClick={() => go(1)} disabled={atCurrentMonth} aria-label={t("history.next")}>
            <Next />
          </Button>
        </div>
        <div className="grid grid-cols-7 gap-1 text-center" role="grid">
          {header.map((d) => (
            <div key={d} className="pb-1 text-[11px] text-faint">
              {weekdayShort(d, locale)}
            </div>
          ))}
          {Array.from({ length: column(days[0]) }, (_, i) => (
            <div key={`pad${i}`} />
          ))}
          {days.map((d) => (
            <DayCell
              key={d}
              date={d}
              day={byDate.get(d)}
              loading={q.isPending}
              today={team.today}
              startDate={team.startDate}
              selected={selected === d}
              onSelect={() => setSelected(d)}
            />
          ))}
        </div>
        <div className="mt-3 border-t pt-3">
          <Legend
            items={[
              { label: t("history.legend.full"), className: "bg-done" },
              { label: t("history.legend.some"), className: "bg-partial" },
              { label: t("history.legend.none"), className: "bg-missed" },
            ]}
          />
        </div>
      </div>
      {q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <DayDetail date={selected} day={byDate.get(selected)} loading={q.isPending} />
      )}
    </>
  );
}

function tone(day: Day | undefined, date: string, today: string, startDate: string) {
  if (!day || date > today) return null;
  if (day.leave && !day.leave.half) return "leave";
  if (!day.workDay || date < startDate) return null;
  const p = day.plan;
  if (!p || p.tasks.length === 0) return date < today ? "none" : null;
  if (p.counts.done === p.counts.total) return "full";
  return "some";
}

function DayCell({
  date,
  day,
  loading,
  today,
  startDate,
  selected,
  onSelect,
}: {
  date: string;
  day?: Day;
  loading: boolean;
  today: string;
  startDate: string;
  selected: boolean;
  onSelect: () => void;
}) {
  const { locale, num } = useI18n();
  const tn = tone(day, date, today, startDate);
  const future = date > today;
  return (
    <button
      type="button"
      role="gridcell"
      aria-selected={selected}
      aria-label={dayLabel(date, locale, { weekday: true })}
      onClick={onSelect}
      disabled={future}
      className={cn(
        "relative flex aspect-square flex-col items-center justify-center rounded-xl text-[14px] tabular transition-colors",
        selected ? "bg-foreground text-background" : "hover:bg-surface-2",
        future && "text-faint opacity-50",
        day && !day.workDay && !selected && "text-faint",
        date === today && !selected && "font-bold text-accent",
      )}
    >
      {num(dayOfMonth(date, locale))}
      <span className="mt-0.5 flex h-1.5 items-center">
        {loading ? null : tn === "leave" ? (
          <Palmtree className={cn("size-2.5", selected ? "text-background" : "text-accent")} />
        ) : tn ? (
          <span className={cn("size-1.5 rounded-full", tn === "full" ? "bg-done" : tn === "some" ? "bg-partial" : "bg-missed")} />
        ) : null}
      </span>
    </button>
  );
}

function DayDetail({ date, day, loading }: { date: string; day?: Day; loading: boolean }) {
  const { t, locale, pct } = useI18n();
  const { team } = useTeam();
  const p = day?.plan;
  const title = dayLabel(date, locale, { weekday: true, year: true });
  if (loading) return <Skeleton className="mt-6 h-40" />;
  let empty: string | null = null;
  if (date > team.today) empty = t("history.future");
  else if (date < team.startDate) empty = t("history.beforeStart");
  else if (day?.leave && !day.leave.half) empty = t("history.leave");
  else if (day && !day.workDay && !p) empty = t("history.offDay");
  else if (!p || p.tasks.length === 0) empty = t("history.noPlan");

  return (
    <Section title={title}>
      {empty ? (
        <Group className="px-4 py-6 text-center text-[14px] text-muted-foreground">{empty}</Group>
      ) : (
        <>
          <div className="mb-3 flex flex-wrap gap-2">
            <Pill className={p!.status === "late" ? "bg-partial-soft text-partial" : "bg-done-soft text-done"}>
              {p!.status === "late" ? t("history.planLate") : t("history.planOnTime")}
            </Pill>
            <Pill
              className={
                !p!.reportStatus
                  ? "bg-missed-soft text-missed"
                  : p!.reportStatus === "late"
                    ? "bg-partial-soft text-partial"
                    : "bg-done-soft text-done"
              }
            >
              {!p!.reportStatus ? t("history.noReport") : p!.reportStatus === "late" ? t("history.reportLate") : t("history.reportOnTime")}
            </Pill>
            {day?.leave?.half && <Pill className="bg-accent-soft text-accent">{t("history.halfLeave")}</Pill>}
            <Pill className="bg-surface-2 text-muted-foreground tabular">
              {t("today.doneOf", { done: p!.counts.done, total: p!.counts.total })}
              {t("common.sep")}
              {pct(p!.counts.rate)}
            </Pill>
          </div>
          <OutcomeBar counts={p!.counts} className="mb-3" />
          <Group>
            {p!.tasks.map((task) => (
              <TaskRow key={task.id} task={task} />
            ))}
          </Group>
          {p!.note && (
            <div className="mt-3 rounded-2xl border bg-surface px-4 py-3">
              <p className="text-[12px] font-medium text-muted-foreground">{t("history.note")}</p>
              <p className="text-[14px] leading-6 whitespace-pre-wrap">{p!.note}</p>
            </div>
          )}
        </>
      )}
    </Section>
  );
}
