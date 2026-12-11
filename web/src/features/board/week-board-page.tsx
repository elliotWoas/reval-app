import { useState } from "react";
import { CalendarDays, Check, ChevronLeft, ChevronRight, Plus, Settings2, Star } from "lucide-react";
import { useUpdateWeekWork, useWeekBoard } from "@/api/hooks";
import type { Team, WeekGoal, WeekWork, WeekWorkAction } from "@/api/types";
import { useTeam } from "@/app/team";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Input, Label, Textarea } from "@/components/ui/field";
import { Group, Row, Section } from "@/components/ui/group";
import { Segmented } from "@/components/ui/segmented";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { addDays, dayLabel, weekStart } from "@/lib/dates";
import { cn } from "@/lib/utils";
import { WeekSwitcher } from "@/features/reports/reports-page";
import { BoardTabs } from "./board-tabs";
import { WeekTemplate } from "./week-template";

type GoalView = { index: number; goal: WeekGoal; work: WeekWork[]; done: number; pending: number };

export function WeekBoardPage() {
  const { team } = useTeam();
  return <TeamWeekBoard key={team.id} team={team} />;
}

function TeamWeekBoard({ team }: { team: Team }) {
  const { t, num, locale } = useI18n();
  const [selectedWeek, setWeek] = useState<string>();
  const start = selectedWeek ?? weekStart(team.today);
  const q = useWeekBoard(team.id, start);
  const [editor, setEditor] = useState(false);
  const [detail, setDetail] = useState<number>();
  const [filter, setFilter] = useState<"all" | "mine">("all");
  const groups = new Map<string, GoalView[]>();
  const work = q.data?.board?.work ?? [];
  const goals = (q.data?.board?.goals ?? []).map((goal, index) => {
    const tasks = work.filter((entry) => entry.goal === index);
    const card = {
      index,
      goal,
      work: tasks,
      done: tasks.filter((entry) => entry.status === "done").length,
      pending: tasks.filter((entry) => entry.status === "review").length,
    };
    const group = groups.get(goal.group) ?? [];
    group.push(card);
    groups.set(goal.group, group);
    return card;
  });
  const selected = detail === undefined ? undefined : goals[detail];
  const visibleGroups = [...groups]
    .map(([label, cards]) => ({
      label,
      cards:
        filter === "all"
          ? cards
          : cards.filter(
              ({ goal, work }) =>
                goal.ownerId === team.membershipId ||
                goal.reviewerId === team.membershipId ||
                work.some((entry) => entry.memberId === team.membershipId),
            ),
    }))
    .filter(({ cards }) => cards.length > 0);
  const achieved = goals.filter((g) => g.done >= g.goal.target).length;
  const pending = goals.reduce((sum, g) => sum + g.pending, 0);
  const Chevron = locale === "fa" ? ChevronLeft : ChevronRight;

  return (
    <>
      <PageHeader
        title={t("weekBoard.title")}
        action={
          team.isOwner ? (
            <Button size="sm" variant="outline" onClick={() => setEditor(true)}>
              <Settings2 />
              {t("weekBoard.template")}
            </Button>
          ) : undefined
        }
      />
      <BoardTabs />
      <WeekSwitcher
        date={start}
        setDate={(date) => {
          setDetail(undefined);
          setWeek(date === weekStart(team.today) ? undefined : date);
        }}
      />
      {q.isPending ? (
        <div className="mt-4">
          <ListSkeleton rows={2} />
        </div>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : goals.length === 0 ? (
        <EmptyState
          icon={<CalendarDays />}
          title={t("weekBoard.empty")}
          body={t(q.data.current ? "weekBoard.emptyCurrent" : "weekBoard.emptyPast")}
        />
      ) : (
        <>
          <div className="mt-4 grid grid-cols-2 divide-x divide-border overflow-hidden rounded-2xl border bg-surface rtl:divide-x-reverse">
            <div className="p-4">
              <p className="text-[13px] text-muted-foreground">{t("weekBoard.goalsMet")}</p>
              <p className="mt-1 text-[24px] font-bold tabular">{t("weekBoard.of", { n: achieved, total: goals.length })}</p>
            </div>
            <div className="p-4">
              <p className="text-[13px] text-muted-foreground">{t("weekBoard.pending")}</p>
              <p className="mt-1 text-[24px] font-bold tabular text-accent">{num(pending)}</p>
            </div>
          </div>
          <div className="mt-4">
            <Segmented
              label={t("weekBoard.title")}
              value={filter}
              onChange={setFilter}
              options={[
                { value: "all", label: t("board.filter.all") },
                { value: "mine", label: t("weekBoard.mine") },
              ]}
            />
          </div>
          {visibleGroups.length === 0 && <p className="mt-4 text-center text-sm text-muted-foreground">{t("weekBoard.noMine")}</p>}
          {visibleGroups.map(({ label, cards }) => (
            <Section key={label} title={label}>
              <div className="grid gap-2 sm:grid-cols-2">
                {cards.map(({ index, goal, done, pending }) => (
                  <button
                    type="button"
                    key={index}
                    onClick={() => setDetail(index)}
                    className="rounded-2xl border bg-surface p-3.5 text-start hover:border-accent/50 focus-visible:outline-2 focus-visible:outline-accent"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <p className="min-w-0 break-words font-semibold">{goal.title}</p>
                      <Chevron className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                    </div>
                    <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-[12px] text-muted-foreground">
                      <span>{goal.ownerName}</span>
                      <span>{t("weekBoard.dueOn", { date: dayLabel(addDays(start, goal.dueDay), locale) })}</span>
                    </div>
                    <div className="mt-3 flex items-center justify-between gap-2 text-sm">
                      <span className={cn("font-semibold tabular", done >= goal.target && "text-done")}>
                        {t("weekBoard.of", { n: done, total: goal.target })}
                      </span>
                      {pending > 0 && <span className="text-[12px] text-partial">{t("weekBoard.pendingCount", { n: pending })}</span>}
                    </div>
                    <progress
                      aria-label={goal.title}
                      max={goal.target}
                      value={Math.min(done, goal.target)}
                      className={cn(
                        "mt-1.5 block h-1.5 w-full appearance-none overflow-hidden rounded-full bg-surface-2 [&::-webkit-progress-bar]:bg-surface-2",
                        done >= goal.target
                          ? "[&::-webkit-progress-value]:bg-done [&::-moz-progress-bar]:bg-done"
                          : "[&::-webkit-progress-value]:bg-accent [&::-moz-progress-bar]:bg-accent",
                      )}
                    />
                  </button>
                ))}
              </div>
            </Section>
          ))}
          <WeekPerformance groups={groups} start={start} />
        </>
      )}
      {editor && <WeekTemplate team={team.id} close={() => setEditor(false)} />}
      {selected && q.data?.board && (
        <GoalSheet
          key={`${start}:${selected.index}`}
          card={selected}
          start={start}
          team={team}
          current={q.data.current}
          revision={q.data.board.revision}
          close={() => setDetail(undefined)}
        />
      )}
    </>
  );
}

function GoalSheet({
  card,
  start,
  team,
  current,
  revision,
  close,
}: {
  card: GoalView;
  start: string;
  team: Team;
  current: boolean;
  revision: number;
  close: () => void;
}) {
  const { t, errorText, num } = useI18n();
  const change = useUpdateWeekWork(team.id, start);
  const [title, setTitle] = useState("");
  const [workID, setWorkID] = useState(() => crypto.randomUUID());
  const [submission, setSubmission] = useState<{ id: string; text: string }>();
  const apply = (action: WeekWorkAction) =>
    change.mutate(action, {
      onSuccess: () => {
        if (action.kind === "create") {
          setTitle("");
          setWorkID(crypto.randomUUID());
        }
        if (action.kind === "submit") setSubmission(undefined);
      },
    });
  const { goal } = card;
  return (
    <Sheet open onOpenChange={close} title={goal.title} description={t("weekBoard.reviewedBy", { name: goal.reviewerName })}>
      <div className="mb-4 rounded-xl bg-surface-2 p-3 text-sm">
        <p className="font-medium">{t("weekBoard.criteria")}</p>
        <p className="mt-1 whitespace-pre-wrap break-words text-muted-foreground">{goal.criteria}</p>
      </div>
      {change.isError && (
        <p role="alert" className="mb-3 text-sm text-missed">
          {errorText(change.error)}
        </p>
      )}
      {card.work.length === 0 && <p className="mb-3 text-sm text-muted-foreground">{t("weekBoard.noWork")}</p>}
      <div className="space-y-2">
        {card.work.map((entry) => {
          const mine = entry.memberId === team.membershipId;
          const canReview = current && !mine && (team.isOwner || team.membershipId === goal.reviewerId);
          return (
            <article key={entry.id} className="space-y-2 rounded-xl border p-3">
              <div className="flex justify-between gap-2">
                <p className="min-w-0 break-words text-sm font-medium">{entry.title}</p>
                <span className="shrink-0 text-xs text-muted-foreground">{t(`weekBoard.status.${entry.status}`)}</span>
              </div>
              <div className="flex gap-2 text-xs text-muted-foreground">
                <span>{entry.memberName}</span>
                {entry.status === "done" && (
                  <span className="inline-flex items-center gap-1">
                    <Star className="size-3" />
                    {num(entry.points)}
                  </span>
                )}
              </div>
              {entry.evidence && <p className="whitespace-pre-wrap break-words text-sm text-muted-foreground">{entry.evidence}</p>}
              {current &&
                mine &&
                entry.status === "draft" &&
                (submission?.id === entry.id ? (
                  <form
                    className="space-y-2"
                    onSubmit={(e) => {
                      e.preventDefault();
                      apply({ id: entry.id, kind: "submit", text: submission.text.trim() });
                    }}
                  >
                    <Label>
                      {t("weekBoard.evidence")}
                      <Textarea
                        required
                        className="mt-1 min-h-16"
                        maxLength={1000}
                        value={submission.text}
                        onChange={(e) => setSubmission({ id: entry.id, text: e.target.value })}
                      />
                    </Label>
                    <Button size="sm" type="submit" loading={change.isPending} disabled={!submission.text.trim()}>
                      {t("weekBoard.submit")}
                    </Button>
                  </form>
                ) : (
                  <Button
                    size="sm"
                    variant="secondary"
                    disabled={change.isPending}
                    onClick={() => setSubmission({ id: entry.id, text: entry.evidence ?? "" })}
                  >
                    {t("weekBoard.submit")}
                  </Button>
                ))}
              {canReview && entry.status === "review" && (
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" disabled={change.isPending} onClick={() => apply({ id: entry.id, kind: "approve", revision })}>
                    <Check />
                    {t("weekBoard.approve")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={change.isPending}
                    onClick={() => apply({ id: entry.id, kind: "return", revision })}
                  >
                    {t("weekBoard.return")}
                  </Button>
                </div>
              )}
            </article>
          );
        })}
      </div>
      {current && (
        <form
          className="mt-4 space-y-2 border-t pt-3"
          onSubmit={(e) => {
            e.preventDefault();
            apply({ id: workID, kind: "create", goal: card.index, text: title.trim() });
          }}
        >
          <Label>
            {t("weekBoard.taskTitle")}
            <Input className="mt-1" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required />
          </Label>
          <Button type="submit" size="sm" variant="outline" loading={change.isPending} disabled={!title.trim()}>
            <Plus />
            {t("weekBoard.addTask")}
          </Button>
        </form>
      )}
    </Sheet>
  );
}

function WeekPerformance({ groups, start }: { groups: Map<string, GoalView[]>; start: string }) {
  const { t, pct, num } = useI18n();
  return (
    <Section title={t("weekBoard.performance")} hint={t("weekBoard.performanceHelp")}>
      <div className="space-y-3">
        {[...groups].map(([group, cards]) => {
          const members = new Map<string, { name: string; goals: number; rate: number; done: number; onTime: number; points: number }>();
          for (const { goal, work, done } of cards) {
            const member = (id: string, name: string) => {
              const row = members.get(id) ?? { name, goals: 0, rate: 0, done: 0, onTime: 0, points: 0 };
              members.set(id, row);
              return row;
            };
            const owner = member(goal.ownerId, goal.ownerName);
            owner.goals++;
            owner.rate += Math.min(1, done / goal.target);
            const due = addDays(start, goal.dueDay);
            for (const entry of work.filter((w) => w.status === "done")) {
              const contributor = member(entry.memberId, entry.memberName);
              contributor.done++;
              contributor.points += entry.points;
              if (entry.submittedOn && entry.submittedOn <= due) contributor.onTime++;
            }
          }
          const rows = [...members]
            .map(([id, row]) => ({ id, ...row, score: row.goals ? row.rate / row.goals : -1 }))
            .sort((a, b) => b.score - a.score || a.name.localeCompare(b.name));
          const ranked = rows.filter((row) => row.goals > 0);
          return (
            <Group key={group}>
              <h3 className="border-b px-4 py-2 text-sm font-semibold">{group}</h3>
              {rows.map((row) => (
                <Row key={row.id}>
                  {ranked.length > 1 && row.goals > 0 && (
                    <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-surface-2 text-xs tabular text-muted-foreground">
                      {num(ranked.findIndex((other) => other.score === row.score) + 1)}
                    </span>
                  )}
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">{row.name}</p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t("weekBoard.deliveries", { done: row.done, onTime: row.onTime, points: row.points })}
                    </p>
                  </div>
                  {row.goals > 0 && <span className="font-semibold tabular text-accent">{pct(row.score)}</span>}
                </Row>
              ))}
            </Group>
          );
        })}
      </div>
    </Section>
  );
}
