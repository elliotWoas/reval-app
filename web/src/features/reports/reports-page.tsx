import { useState } from "react";
import { ChevronLeft, ChevronRight, Repeat2 } from "lucide-react";
import { useWeek } from "@/api/hooks";
import type { Week, Weekly } from "@/api/types";
import { useTeam } from "@/app/team";
import { DayBars, Legend, OutcomeBar } from "@/components/charts";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Group, Row, Section } from "@/components/ui/group";
import { useI18n } from "@/i18n";
import { addDays, shortDay, weekStart, weekdayShort } from "@/lib/dates";
import { cn } from "@/lib/utils";

export function WeekSwitcher({ date, setDate }: { date: string; setDate: (d: string) => void }) {
  const { t, locale } = useI18n();
  const { team } = useTeam();
  const start = weekStart(date);
  const current = start === weekStart(team.today);
  const Prev = locale === "fa" ? ChevronRight : ChevronLeft;
  const Next = locale === "fa" ? ChevronLeft : ChevronRight;
  return (
    <div className="flex items-center justify-between rounded-2xl border bg-surface px-1.5 py-1.5">
      <Button size="icon" variant="ghost" onClick={() => setDate(addDays(start, -7))} aria-label={t("reports.prevWeek")}>
        <Prev />
      </Button>
      <div className="text-center">
        <p className="text-[14px] font-semibold">
          {current
            ? t("reports.thisWeek")
            : t("reports.weekOf", { from: shortDay(start, locale), to: shortDay(addDays(start, 6), locale) })}
        </p>
        {current && (
          <p className="text-[12px] text-faint">
            {t("reports.weekOf", { from: shortDay(start, locale), to: shortDay(addDays(start, 6), locale) })}
          </p>
        )}
      </div>
      <Button size="icon" variant="ghost" onClick={() => setDate(addDays(start, 7))} disabled={current} aria-label={t("reports.nextWeek")}>
        <Next />
      </Button>
    </div>
  );
}

/** A labelled figure. The explanation says exactly how it is calculated. */
export function Figure({
  label,
  value,
  help,
  delta,
  className,
}: {
  label: string;
  value: string;
  help?: string;
  delta?: string;
  className?: string;
}) {
  return (
    <div className={cn("rounded-2xl border bg-surface p-4", className)}>
      <p className="text-[13px] text-muted-foreground">{label}</p>
      <p className="mt-0.5 text-[26px] font-bold leading-9 tabular">{value}</p>
      {delta ? <p className="text-[12px] text-muted-foreground tabular">{delta}</p> : null}
      {help ? <p className="mt-1.5 text-[11px] leading-4 text-faint">{help}</p> : null}
    </div>
  );
}

export function ReportsPage() {
  const { t } = useI18n();
  const { team } = useTeam();
  const [date, setDate] = useState(team.today);
  const q = useWeek(team.id, weekStart(date) > team.today ? team.today : date);
  return (
    <>
      <PageHeader title={t("reports.title")} />
      <WeekSwitcher date={date} setDate={setDate} />
      {q.isPending ? (
        <div className="mt-6">
          <ListSkeleton rows={2} />
        </div>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <WeekBody w={q.data} />
      )}
    </>
  );
}

function WeekBody({ w }: { w: Week }) {
  const { t, locale, pct, num } = useI18n();
  const { team, me } = useTeam();
  const s = w.this;
  if (!s) return <EmptyState title={t("reports.notMember")} />;
  const delta = (cur: number, prev: Weekly | null, pick: (x: Weekly) => number) => {
    if (!prev) return undefined;
    const d = Math.round((cur - pick(prev)) * 100);
    return t("reports.vsPrev", { n: (d > 0 ? "+" : "") + num(d) });
  };
  const reasons = Object.entries(s.reasonCounts).sort((a, b) => b[1] - a[1]);
  const maxReason = Math.max(1, ...reasons.map((r) => r[1]));
  return (
    <div className="animate-[rise_240ms_ease-out]">
      <div className="mt-4 grid grid-cols-2 gap-3">
        <Figure
          label={t("reports.rate")}
          value={s.counts.total ? pct(s.counts.rate) : "—"}
          delta={s.counts.total ? delta(s.counts.rate, w.prev, (x) => x.counts.rate) : undefined}
          help={t("reports.rateHelp")}
        />
        <Figure
          label={t("reports.punctuality")}
          value={s.activeDays ? pct(s.punctuality) : "—"}
          delta={s.activeDays ? delta(s.punctuality, w.prev, (x) => x.punctuality) : undefined}
          help={t("reports.punctualityHelp", { n: s.activeDays })}
        />
        <Figure label={t("reports.streak")} value={num(s.streak)} />
        <Figure label={t("reports.leaveDays")} value={num(s.leaveDays)} />
      </div>

      <Section title={t("reports.byDay")}>
        <div className="rounded-2xl border bg-surface p-4">
          {s.counts.total === 0 ? (
            <p className="py-6 text-center text-[14px] text-muted-foreground">{t("reports.noData")}</p>
          ) : (
            <DayBars
              ariaLabel={t("reports.byDay")}
              data={w.days.map((d) => ({
                key: d.date,
                label: weekdayShort(d.date, locale),
                counts: d.workDay && d.date <= w.upTo ? d.counts : null,
                marker: d.onLeave ? "🌴" : undefined,
                highlight: d.date === team.today,
              }))}
            />
          )}
          <div className="mt-3 border-t pt-3">
            <Legend
              items={[
                { label: t("task.status.done"), className: "bg-done" },
                { label: t("task.status.partial"), className: "bg-partial" },
                { label: t("task.status.not_done"), className: "bg-missed" },
                { label: t("reports.unknown"), className: "bg-input" },
              ]}
            />
          </div>
        </div>
      </Section>

      {s.counts.total > 0 && (
        <Section title={t("reports.outcomes")}>
          <Group>
            <div className="px-4 pt-4 pb-2">
              <OutcomeBar counts={s.counts} />
            </div>
            {(
              [
                ["task.status.done", s.counts.done, "bg-done"],
                ["task.status.partial", s.counts.partial, "bg-partial"],
                ["task.status.not_done", s.counts.notDone, "bg-missed"],
                ["reports.unknown", s.counts.unknown, "bg-input"],
              ] as const
            ).map(([k, n, c]) => (
              <Row key={k} className="min-h-11 py-2">
                <span className={cn("size-2 rounded-full", c)} />
                <span className="flex-1 text-[14px]">{t(k)}</span>
                <span className="text-[14px] font-medium tabular">{num(n)}</span>
              </Row>
            ))}
          </Group>
        </Section>
      )}

      {reasons.length > 0 && (
        <Section title={t("reports.reasons")}>
          <Group className="space-y-3 p-4">
            {reasons.map(([r, n]) => (
              <div key={r}>
                <div className="mb-1 flex justify-between text-[13px]">
                  <span>{t(`reason.${r}` as never) || r}</span>
                  <span className="tabular text-muted-foreground">{num(n)}</span>
                </div>
                <div className="h-1.5 rounded-full bg-surface-2">
                  <div className="h-full rounded-full bg-missed/70" style={{ width: `${(n / maxReason) * 100}%` }} />
                </div>
              </div>
            ))}
          </Group>
        </Section>
      )}

      {s.stuck.length > 0 && (
        <Section title={t("reports.stuck")} hint={t("reports.stuckHelp", { n: me.limits.stuckCarryDays })}>
          <Group>
            {s.stuck.map((x) => (
              <Row key={x}>
                <Repeat2 className="size-4 shrink-0 text-partial" />
                <span className="text-[14px]">{x}</span>
              </Row>
            ))}
          </Group>
        </Section>
      )}
    </div>
  );
}
