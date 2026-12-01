import { useState } from "react";
import { toast } from "sonner";
import { Ban, BellRing, Check, Copy, Hand, MoonStar, Palmtree, Users } from "lucide-react";
import { useAdminLeaves, useAdminToday, useAdminWeek, useDecideLeave, useOwnerNote, usePulse, useRemind } from "@/api/hooks";
import type { Counts, Task, TeamRow } from "@/api/types";
import { useTeam } from "@/app/team";
import { OutcomeBar, ProgressRing } from "@/components/charts";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Pill } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Label, Textarea } from "@/components/ui/field";
import { Group, Row, Section } from "@/components/ui/group";
import { Sheet } from "@/components/ui/sheet";
import { Figure, WeekSwitcher } from "@/features/reports/reports-page";
import { TaskRow } from "@/features/today/task-row";
import { useI18n } from "@/i18n";
import { dayLabel } from "@/lib/dates";
import { haptic } from "@/lib/telegram";
import { cn } from "@/lib/utils";

export function TeamPage() {
  const { t } = useI18n();
  const { team } = useTeam();
  return (
    <>
      <PageHeader title={team.name} subtitle={team.isOwner ? t("me.owner") : t("me.member")} />
      {team.isOwner ? <OwnerTeam /> : <MemberPulse />}
    </>
  );
}

function Summary({
  counts,
  members,
  submitted,
  reported,
  onLeave,
}: {
  counts: Counts;
  members: number;
  submitted: number;
  reported: number;
  onLeave: number;
}) {
  const { t, num, pct } = useI18n();
  const active = members - onLeave;
  return (
    <div className="rounded-2xl border bg-surface p-4">
      <div className="flex items-center gap-4">
        <ProgressRing rate={counts.rate} size={76} stroke={7}>
          <span className="text-[17px] font-bold tabular">{pct(counts.rate)}</span>
        </ProgressRing>
        <div className="min-w-0 flex-1">
          <p className="text-[16px] font-semibold">{t("team.submitted", { n: submitted, total: active })}</p>
          <p className="text-[13px] text-muted-foreground">{t("today.doneOf", { done: counts.done, total: counts.total })}</p>
          <OutcomeBar counts={counts} className="mt-2" />
        </div>
      </div>
      <div className="mt-4 grid grid-cols-3 gap-2 border-t pt-3 text-center">
        <div>
          <p className="text-[18px] font-semibold tabular">{num(reported)}</p>
          <p className="text-[11px] text-muted-foreground">{t("team.reported")}</p>
        </div>
        <div>
          <p className="text-[18px] font-semibold tabular">{num(onLeave)}</p>
          <p className="text-[11px] text-muted-foreground">{t("team.onLeave")}</p>
        </div>
        <div>
          <p className="text-[18px] font-semibold tabular">{num(members)}</p>
          <p className="text-[11px] text-muted-foreground">{t("team.members")}</p>
        </div>
      </div>
    </div>
  );
}

// ---- member: an anonymous aggregate only

function MemberPulse() {
  const { t } = useI18n();
  const { team } = useTeam();
  const q = usePulse(team.id);
  if (q.isPending) return <ListSkeleton rows={1} />;
  if (q.isError) return <ErrorState error={q.error} onRetry={() => q.refetch()} />;
  const p = q.data;
  return (
    <Section title={t("team.todayTitle")} hint={t("team.memberView")} className="mt-0">
      {!p.workDay ? (
        <Group className="px-4 py-6 text-center text-[14px] text-muted-foreground">{t("team.offDay")}</Group>
      ) : (
        <Summary counts={p.counts} members={p.members} submitted={p.submitted} reported={p.reported} onLeave={p.onLeave} />
      )}
    </Section>
  );
}

// ---- owner

function OwnerTeam() {
  const { t } = useI18n();
  const { team } = useTeam();
  const today = useAdminToday(team.id, true);
  const [row, setRow] = useState<TeamRow | null>(null);

  return (
    <div className="animate-[rise_240ms_ease-out]">
      {today.isPending ? (
        <ListSkeleton />
      ) : today.isError ? (
        <ErrorState error={today.error} onRetry={() => today.refetch()} />
      ) : !today.data.workDay ? (
        <Group className="px-4 py-6 text-center text-[14px] text-muted-foreground">{t("team.offDay")}</Group>
      ) : today.data.rows.length === 0 ? (
        <EmptyState icon={<Users />} title={t("team.empty")} />
      ) : (
        <>
          <Summary
            counts={today.data.counts}
            members={today.data.rows.length}
            submitted={today.data.rows.filter((r) => r.plan && r.plan.status !== "missing" && !r.leave).length}
            reported={today.data.rows.filter((r) => r.plan?.reportStatus).length}
            onLeave={today.data.rows.filter((r) => r.leave && !r.leave.half).length}
          />
          <Section title={t("team.members")}>
            <Group>
              {today.data.rows.map((r) => (
                <MemberLine
                  key={r.member.membershipId}
                  row={r}
                  eveningStarted={["evening", "late_report", "closed"].includes(today.data.window.phase)}
                  dayStarted={today.data.window.phase !== "before"}
                  onOpen={() => setRow(r)}
                />
              ))}
            </Group>
          </Section>
        </>
      )}
      <LeavesSection />
      <TeamWeekSection />
      <InviteSection />
      <MemberSheet row={row} date={today.data?.date ?? team.today} onOpenChange={(o) => !o && setRow(null)} />
    </div>
  );
}

function MemberLine({
  row,
  eveningStarted,
  dayStarted,
  onOpen,
}: {
  row: TeamRow;
  eveningStarted: boolean;
  dayStarted: boolean;
  onOpen: () => void;
}) {
  const { t, errorText } = useI18n();
  const { team } = useTeam();
  const remind = useRemind(team.id);
  const [sent, setSent] = useState(false);
  const p = row.plan;
  const fullLeave = row.leave && !row.leave.half;
  const submitted = p && (p.status === "submitted" || p.status === "late");
  const needs = dayStarted && !fullLeave && !row.blocked && (!submitted || (eveningStarted && !p?.reportStatus));
  let status: React.ReactNode;
  if (fullLeave)
    status = (
      <span className="inline-flex items-center gap-1">
        <Palmtree className="size-3.5" />
        {t("team.onLeave")}
      </span>
    );
  else if (row.blocked)
    status = (
      <span className="inline-flex items-center gap-1 text-missed">
        <Ban className="size-3.5" />
        {t("team.blocked")}
      </span>
    );
  else if (!submitted) status = t("team.noPlan");
  else status = t("today.doneOf", { done: p!.counts.done, total: p!.counts.total });

  return (
    <div className="flex items-center gap-3 px-4 py-3 [&:not(:last-child)]:border-b">
      <button
        type="button"
        onClick={onOpen}
        disabled={!submitted}
        className="flex min-w-0 flex-1 items-center gap-3 text-start disabled:cursor-default"
      >
        <span className="grid size-9 shrink-0 place-items-center rounded-full bg-surface-2 text-[14px] font-semibold text-muted-foreground">
          {row.member.displayName.slice(0, 1)}
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-1.5">
            <span className="truncate text-[15px] font-medium">{row.member.displayName}</span>
            {p?.status === "late" && <Pill className="h-5 bg-partial-soft px-1.5 text-[11px] text-partial">{t("team.late")}</Pill>}
            {p?.stuck && <Hand className="size-3.5 shrink-0 text-partial" aria-label={t("team.stuck")} />}
            {p?.reportStatus && <MoonStar className="size-3.5 shrink-0 text-done" aria-label={t("team.reported")} />}
          </span>
          <span className="block text-[12px] text-muted-foreground">{status}</span>
          {submitted && p!.counts.total > 0 && <OutcomeBar counts={p!.counts} className="mt-1.5 h-1" />}
        </span>
      </button>
      {needs && (
        <Button
          size="sm"
          variant={sent ? "ghost" : "secondary"}
          disabled={sent}
          loading={remind.isPending}
          aria-label={`${t("team.remind")} ${row.member.displayName}`}
          onClick={() =>
            remind.mutate(row.member.membershipId, {
              onSuccess: () => {
                setSent(true);
                haptic("success");
                toast.success(t("team.reminded"));
              },
              onError: (e) => toast.error(errorText(e)),
            })
          }
        >
          {sent ? <Check /> : <BellRing />}
          {sent ? null : t("team.remind")}
        </Button>
      )}
    </div>
  );
}

function MemberSheet({ row, date, onOpenChange }: { row: TeamRow | null; date: string; onOpenChange: (o: boolean) => void }) {
  const { t, locale, errorText } = useI18n();
  const { me, team } = useTeam();
  const noteM = useOwnerNote(team.id);
  const [noteFor, setNoteFor] = useState<Task | null>(null);
  const [note, setNote] = useState("");
  const p = row?.plan;
  return (
    <Sheet
      open={!!row}
      onOpenChange={(o) => {
        if (!o) setNoteFor(null);
        onOpenChange(o);
      }}
      title={row?.member.displayName ?? ""}
      description={t("team.memberDetail") + t("common.sep") + dayLabel(date, locale, { weekday: true })}
    >
      {p && (
        <>
          <Group>
            {p.tasks.map((task) => (
              <TaskRow
                key={task.id}
                task={task}
                onOpen={() => {
                  setNoteFor(task);
                  setNote(task.ownerNote ?? "");
                }}
              />
            ))}
          </Group>
          {p.note && <p className="mt-3 rounded-xl bg-surface-2 px-3.5 py-2.5 text-[14px] leading-6">{p.note}</p>}
          {noteFor && (
            <div className="mt-4">
              <Label htmlFor="owner-note">
                {t("team.addNote")}: {noteFor.text}
              </Label>
              <Textarea
                id="owner-note"
                rows={3}
                value={note}
                maxLength={me.limits.noteMaxLen}
                onChange={(e) => setNote(e.target.value)}
                placeholder={t("team.notePlaceholder")}
              />
              <Button
                className="mt-2 w-full"
                disabled={!note.trim()}
                loading={noteM.isPending}
                onClick={() =>
                  noteM.mutate(
                    { membershipId: row!.member.membershipId, date, taskId: noteFor.id, note: note.trim() },
                    {
                      onSuccess: () => {
                        toast.success(t("team.noteSent"));
                        setNoteFor(null);
                        onOpenChange(false);
                      },
                      onError: (e) => toast.error(errorText(e)),
                    },
                  )
                }
              >
                {t("team.sendNote")}
              </Button>
            </div>
          )}
        </>
      )}
    </Sheet>
  );
}

function LeavesSection() {
  const { t, locale, errorText } = useI18n();
  const { team } = useTeam();
  const q = useAdminLeaves(team.id, true);
  const decide = useDecideLeave(team.id);
  if (q.isPending || q.isError) return null;
  return (
    <Section title={t("team.leaves")}>
      {q.data.length === 0 ? (
        <Group className="px-4 py-5 text-center text-[14px] text-muted-foreground">{t("team.noLeaves")}</Group>
      ) : (
        <Group>
          {q.data.map(({ member, leave }) => {
            const pending = team.leaveApproval && leave.status === "registered";
            return (
              <Row key={member.membershipId + leave.date} className="flex-wrap">
                <div className="min-w-0 flex-1">
                  <p className="text-[15px] font-medium">{member.displayName}</p>
                  <p className="text-[12px] text-muted-foreground">
                    {dayLabel(leave.date, locale, { weekday: true })}
                    {leave.half ? t("common.sep") + t("leave.half") : ""}
                    {leave.note ? t("common.sep") + leave.note : ""}
                  </p>
                </div>
                {pending ? (
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={decide.isPending}
                      onClick={() =>
                        decide.mutate(
                          { membershipId: member.membershipId, date: leave.date, approve: false },
                          { onSuccess: () => toast(t("team.rejected")), onError: (e) => toast.error(errorText(e)) },
                        )
                      }
                    >
                      {t("team.reject")}
                    </Button>
                    <Button
                      size="sm"
                      disabled={decide.isPending}
                      onClick={() =>
                        decide.mutate(
                          { membershipId: member.membershipId, date: leave.date, approve: true },
                          { onSuccess: () => toast.success(t("team.approved")), onError: (e) => toast.error(errorText(e)) },
                        )
                      }
                    >
                      {t("team.approve")}
                    </Button>
                  </div>
                ) : (
                  <Pill className={cn(leave.status === "approved" ? "bg-done-soft text-done" : "bg-surface-2 text-muted-foreground")}>
                    {t(`leave.status.${leave.status}`)}
                  </Pill>
                )}
              </Row>
            );
          })}
        </Group>
      )}
    </Section>
  );
}

function TeamWeekSection() {
  const { t, pct, num } = useI18n();
  const { team } = useTeam();
  const [date, setDate] = useState(team.today);
  const q = useAdminWeek(team.id, date, true);
  return (
    <Section title={t("team.weekTitle")} hint={t("team.weekNote")}>
      <WeekSwitcher date={date} setDate={setDate} />
      {q.isPending ? (
        <div className="mt-3">
          <ListSkeleton rows={2} />
        </div>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <>
          <div className="mt-3 grid grid-cols-2 gap-3">
            <Figure
              label={t("reports.rate")}
              value={q.data.team.counts.total ? pct(q.data.team.counts.rate) : "—"}
              help={t("reports.rateHelp")}
            />
            <Figure
              label={t("reports.punctuality")}
              value={q.data.team.activeDays ? pct(q.data.team.punctuality) : "—"}
              help={t("reports.punctualityHelp", { n: q.data.team.activeDays })}
            />
          </div>
          {q.data.mostPunctual && q.data.mostPunctualDays > 0 && (
            <p className="mt-3 rounded-xl bg-accent-soft px-3.5 py-2.5 text-[13px] text-accent">
              {t("team.mostPunctual", { name: q.data.mostPunctual, n: q.data.mostPunctualDays })}
            </p>
          )}
          <Group className="mt-3">
            {q.data.members.map((m) => (
              <Row key={m.member.membershipId}>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[15px] font-medium">{m.member.displayName}</p>
                  <p className="text-[12px] text-muted-foreground tabular">
                    {t("today.doneOf", { done: m.this.counts.done, total: m.this.counts.total })}
                    {t("common.sep")}
                    {t("reports.punctuality")} {m.this.activeDays ? `${num(m.this.punctualDays)}/${num(m.this.activeDays)}` : "—"}
                  </p>
                </div>
                <span className="text-[15px] font-semibold tabular">{m.this.counts.total ? pct(m.this.counts.rate) : "—"}</span>
              </Row>
            ))}
          </Group>
        </>
      )}
    </Section>
  );
}

function InviteSection() {
  const { t } = useI18n();
  const { team } = useTeam();
  const [copied, setCopied] = useState(false);
  if (!team.inviteKey) return null;
  return (
    <Section title={t("team.invite")} hint={t("team.inviteHelp")}>
      <Group className="flex items-center gap-3 px-4 py-3">
        <code dir="ltr" className="flex-1 text-[18px] font-semibold tracking-[0.12em]">
          {team.inviteKey}
        </code>
        <Button
          size="sm"
          variant="secondary"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(team.inviteKey!);
              setCopied(true);
              haptic("success");
              toast.success(t("team.copied"));
            } catch {
              /* clipboard unavailable: the key stays visible */
            }
          }}
        >
          {copied ? <Check /> : <Copy />}
          {t("team.copy")}
        </Button>
      </Group>
    </Section>
  );
}
