import { useState } from "react";
import { toast } from "sonner";
import { CalendarOff, Hand, ListPlus, MoonStar, Palmtree, PenLine, Plus, Repeat2, Star } from "lucide-react";
import { Link } from "react-router";
import { useBoardPoints, useCarry, useSetStatus, useToday } from "@/api/hooks";
import type { Task, Today } from "@/api/types";
import { useTeam } from "@/app/team";
import { DayRail } from "@/components/day-rail";
import { OutcomeBar, ProgressRing } from "@/components/charts";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Group, Section } from "@/components/ui/group";
import { useI18n } from "@/i18n";
import { dayLabel, timeLabel } from "@/lib/dates";
import { haptic } from "@/lib/telegram";
import { AddTasksSheet, ReportSheet, TaskSheet } from "./sheets";
import { TaskRow } from "./task-row";
import { TodayBoard } from "@/features/board/today-board";

function greetingKey(hour: number) {
  if (hour < 5) return "greet.night" as const;
  if (hour < 12) return "greet.morning" as const;
  if (hour < 17) return "greet.day" as const;
  if (hour < 21) return "greet.evening" as const;
  return "greet.night" as const;
}

export function TodayPage() {
  const { t, locale } = useI18n();
  const { team } = useTeam();
  const q = useToday(team.id);
  const d = q.data;
  const hour = d ? Number(timeLabel(d.now, "en", team.timezone).slice(0, 2)) : 9;

  return (
    <>
      <PageHeader
        title={t(greetingKey(hour), { name: team.displayName })}
        subtitle={d ? dayLabel(d.date, locale, { weekday: true }) : " "}
        action={<TodayPoints teamId={team.id} />}
      />
      {q.isPending ? <ListSkeleton /> : q.isError ? <ErrorState error={q.error} onRetry={() => q.refetch()} /> : <TodayBody d={d!} />}
    </>
  );
}

function TodayPoints({ teamId }: { teamId: string }) {
  const { t, num } = useI18n();
  const { data, isPending } = useBoardPoints(teamId);
  const total = data?.total;
  return (
    <Link
      to="/me#points"
      aria-label={total === undefined ? t("me.pointsTitle") : t("me.pointsOpen", { n: total })}
      className="mb-1 inline-flex h-10 shrink-0 items-center gap-1.5 rounded-full border border-partial/25 bg-partial-soft px-2.5 text-sm font-bold text-partial transition-colors hover:border-partial/60 sm:px-3"
    >
      <Star aria-hidden className="size-4 shrink-0 fill-current motion-safe:animate-[points-star-hop_4s_ease-in-out_infinite]" />
      <span className="tabular">{total === undefined ? (isPending ? "…" : "–") : num(total)}</span>
    </Link>
  );
}

function TodayBody({ d }: { d: Today }) {
  const { t, locale, pct, errorText } = useI18n();
  const { team } = useTeam();
  const [sheet, setSheet] = useState<"add" | "replace" | "report" | null>(null);
  const [openTask, setOpenTask] = useState<Task | null>(null);
  const carry = useCarry(team.id);
  const setStatus = useSetStatus(team.id, d.date);
  const w = d.window;
  const plan = d.plan;
  const tz = team.timezone;

  const phaseTime: Record<string, string> = {
    before: w.morningAt,
    planning: w.deadlineAt,
    working: w.eveningAt,
    evening: w.summaryAt,
    late_report: w.closeAt,
  };
  const phaseText = t(`phase.${w.phase}`, { time: phaseTime[w.phase] ? timeLabel(phaseTime[w.phase], locale, tz) : "" });

  const canPlan = d.workDay && !d.onLeave && d.participates && w.reportAccepted;
  const canEdit = canPlan;
  const needsReport = !!plan && plan.tasks.length > 0 && !plan.reportStatus && (w.phase === "evening" || w.phase === "late_report");
  const showCarry = canEdit && d.carry.length > 0;

  const toggle = (task: Task) => {
    if (!canEdit) return setOpenTask(task);
    if (task.effectiveFinal === "done") return setOpenTask(task);
    haptic("success");
    setStatus.mutate({ taskId: task.id, status: "done" }, { onError: (e) => toast.error(errorText(e)) });
  };

  return (
    <div className="animate-[rise_240ms_ease-out]">
      <DayRail schedule={team.schedule} window={w} now={d.now} timezone={tz} />
      <p className="mt-3 px-1 text-[14px] leading-6 text-muted-foreground">{phaseText}</p>

      {!d.workDay ? (
        <EmptyState icon={<CalendarOff />} title={t("phase.off")} body={t("today.offBody")} />
      ) : d.onLeave ? (
        <EmptyState icon={<Palmtree />} title={t("phase.leave")} body={t("today.leaveBody")} />
      ) : !d.participates ? (
        <EmptyState icon={<CalendarOff />} title={t("today.notParticipating")} />
      ) : (
        <>
          {plan && plan.tasks.length > 0 && (
            <div className="mt-5 flex items-center gap-5 rounded-2xl border bg-surface p-4">
              <ProgressRing rate={plan.counts.rate}>
                <span className="text-[20px] font-bold tabular">{pct(plan.counts.rate)}</span>
              </ProgressRing>
              <div className="min-w-0 flex-1">
                <p className="text-[13px] text-muted-foreground">{t("today.progress")}</p>
                <p className="text-[17px] font-semibold">{t("today.doneOf", { done: plan.counts.done, total: plan.counts.total })}</p>
                <OutcomeBar counts={plan.counts} className="mt-2.5" />
                <p className="mt-2 text-[11px] leading-4 text-faint">{t("today.rateHint")}</p>
              </div>
            </div>
          )}

          {(plan?.status === "late" || plan?.stuck || plan?.reportStatus) && (
            <div className="mt-3 flex flex-wrap gap-2 px-1 text-[12px]">
              {plan?.status === "late" && <span className="rounded-full bg-partial-soft px-2.5 py-1 text-partial">{t("today.late")}</span>}
              {plan?.stuck && (
                <span className="inline-flex items-center gap-1 rounded-full bg-partial-soft px-2.5 py-1 text-partial">
                  <Hand className="size-3.5" />
                  {t("today.stuckFlag")}
                </span>
              )}
              {plan?.reportStatus && (
                <span className="inline-flex items-center gap-1 rounded-full bg-done-soft px-2.5 py-1 text-done">
                  <MoonStar className="size-3.5" />
                  {plan.reportStatus === "late" ? t("today.reportDoneLate") : t("today.reportDone")}
                </span>
              )}
            </div>
          )}

          {needsReport && (
            <Button size="lg" className="mt-5 w-full" onClick={() => setSheet("report")}>
              <MoonStar />
              {t("today.reportAction")}
            </Button>
          )}

          {canEdit && <TodayBoard today={d} />}

          {showCarry && (
            <div className="mt-4 flex items-center gap-3 rounded-2xl border border-dashed border-input bg-surface px-4 py-3">
              <Repeat2 className="size-5 shrink-0 text-accent" />
              <p className="min-w-0 flex-1 text-[14px]">{t("today.carry", { n: d.carry.length })}</p>
              <Button
                size="sm"
                variant="quiet"
                loading={carry.isPending}
                onClick={() =>
                  carry.mutate(undefined, {
                    onSuccess: () => toast.success(t("today.carried")),
                    onError: (e) => toast.error(errorText(e)),
                  })
                }
              >
                {t("today.carryAction")}
              </Button>
            </div>
          )}

          {plan && plan.tasks.length > 0 ? (
            <Section
              title={t("today.tasksTitle")}
              action={
                canEdit ? (
                  <div className="flex gap-1">
                    {w.planWindowOpen && (
                      <Button size="sm" variant="ghost" onClick={() => setSheet("replace")} aria-label={t("today.editPlan")}>
                        <PenLine />
                      </Button>
                    )}
                    <Button size="sm" variant="quiet" onClick={() => setSheet("add")}>
                      <Plus />
                      {t("today.addMore")}
                    </Button>
                  </div>
                ) : null
              }
            >
              <Group>
                {plan.tasks.map((task) => (
                  <TaskRow key={task.id} task={task} onToggle={() => toggle(task)} onOpen={() => setOpenTask(task)} />
                ))}
              </Group>
            </Section>
          ) : canPlan ? (
            <EmptyState
              className="mt-2"
              icon={<ListPlus />}
              title={t("today.empty.title")}
              body={t("today.empty.body")}
              action={
                <Button size="lg" onClick={() => setSheet("add")}>
                  <Plus />
                  {t("today.addTasks")}
                </Button>
              }
            />
          ) : (
            <EmptyState className="mt-2" icon={<CalendarOff />} title={t("phase.closed")} />
          )}
        </>
      )}

      <AddTasksSheet
        open={sheet === "add" || sheet === "replace"}
        replace={sheet === "replace"}
        onOpenChange={(o) => !o && setSheet(null)}
        today={d}
      />
      <ReportSheet open={sheet === "report"} onOpenChange={(o) => !o && setSheet(null)} today={d} />
      <TaskSheet task={openTask} today={d} onOpenChange={(o) => !o && setOpenTask(null)} />
    </div>
  );
}
