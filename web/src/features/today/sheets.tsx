import { useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import { Hand } from "lucide-react";
import { useAddTasks, useSetProgress, useSetStatus, useStuck, useSubmitReport } from "@/api/hooks";
import type { Final, Task, Today } from "@/api/types";
import { usePrimaryAction } from "@/app/navigation";
import { useTeam } from "@/app/team";
import { finalTone } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Label, Textarea } from "@/components/ui/field";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { haptic } from "@/lib/telegram";
import { cn } from "@/lib/utils";

const FINALS: Final[] = ["done", "partial", "not_done"];

// ---- add or rewrite the plan

export function AddTasksSheet({
  open,
  onOpenChange,
  today,
  replace,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  today: Today;
  replace: boolean;
}) {
  const { t, errorText } = useI18n();
  const { me, team } = useTeam();
  const add = useAddTasks(team.id);
  const [text, setText] = useState("");
  useEffect(() => {
    if (open) setText(replace && today.plan ? today.plan.tasks.map((x) => (x.important ? "!" : "") + x.text).join("\n") : "");
  }, [open, replace, today.plan]);

  const lines = text.split("\n").filter((l) => l.trim() !== "").length;
  const existing = replace ? 0 : (today.plan?.tasks.length ?? 0);
  const tooMany = lines + existing > me.limits.maxTasks;
  const submit = () => {
    if (lines === 0 || tooMany || add.isPending) return;
    add.mutate(
      { text, replace },
      {
        onSuccess: () => {
          haptic("success");
          toast.success(t("add.saved"));
          onOpenChange(false);
        },
        onError: (e) => {
          haptic("error");
          toast.error(errorText(e));
        },
      },
    );
  };
  const label = today.plan ? (replace ? t("add.submit") : t("add.submitMore")) : t("add.submit");
  const native = usePrimaryAction(open, { text: label, onClick: submit, disabled: lines === 0 || tooMany, loading: add.isPending });

  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      title={replace ? t("add.titleReplace") : t("add.title")}
      footer={
        native ? undefined : (
          <Button className="w-full" size="lg" onClick={submit} disabled={lines === 0 || tooMany} loading={add.isPending}>
            {label}
          </Button>
        )
      }
    >
      {!today.window.planWindowOpen && (
        <p className="mb-3 rounded-xl bg-partial-soft px-3 py-2 text-[13px] text-partial">{t("add.lateNote")}</p>
      )}
      {replace && <p className="mb-3 text-[13px] text-muted-foreground">{t("add.replaceNote")}</p>}
      <Textarea
        autoFocus
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder={t("add.placeholder")}
        rows={7}
        maxLength={me.limits.maxTasks * (me.limits.taskMaxLen + 2)}
        aria-label={t("add.title")}
      />
      <p className={cn("mt-2 text-[12px] tabular", tooMany ? "text-missed" : "text-faint")}>
        {t("add.hint", { n: lines + existing, max: me.limits.maxTasks })}
      </p>
    </Sheet>
  );
}

// ---- one task: progress, outcome, reason, stuck

export function TaskSheet({ task, today, onOpenChange }: { task: Task | null; today: Today; onOpenChange: (o: boolean) => void }) {
  const { t, errorText } = useI18n();
  const { me, team } = useTeam();
  const date = today.date;
  const setStatus = useSetStatus(team.id, date);
  const setProgress = useSetProgress(team.id, date);
  const stuck = useStuck(team.id, date);
  const [reasonFor, setReasonFor] = useState(false);
  useEffect(() => setReasonFor(false), [task?.id]);

  // keep the sheet's task fresh from the cache-backed today view
  const current = useMemo(() => today.plan?.tasks.find((x) => x.id === task?.id) ?? task, [today, task]);
  const editable = today.window.reportAccepted;
  const onErr = (e: unknown) => {
    haptic("error");
    toast.error(errorText(e));
  };

  if (!current)
    return (
      <Sheet open={false} onOpenChange={onOpenChange} title="">
        {null}
      </Sheet>
    );
  const f = current.effectiveFinal;

  const choose = (status: Final, reason?: string) => {
    if (status === "not_done" && reason === undefined) {
      setReasonFor(true);
      return;
    }
    haptic(status === "done" ? "success" : "select");
    setStatus.mutate({ taskId: current.id, status, reason }, { onError: onErr, onSuccess: () => setReasonFor(false) });
  };

  return (
    <Sheet open={!!task} onOpenChange={onOpenChange} title={current.text}>
      {current.ownerNote && (
        <div className="mb-4 rounded-xl bg-accent-soft px-3.5 py-2.5">
          <p className="text-[12px] font-medium text-accent">{t("today.ownerNote")}</p>
          <p className="text-[14px] leading-6">{current.ownerNote}</p>
        </div>
      )}
      {!editable && <p className="mb-4 text-[13px] text-muted-foreground">{t("task.readOnly")}</p>}

      <Label>{t("task.setStatus")}</Label>
      <div className="grid grid-cols-3 gap-2">
        {FINALS.map((s) => (
          <button
            key={s}
            type="button"
            disabled={!editable || setStatus.isPending}
            onClick={() => choose(s)}
            aria-pressed={f === s}
            className={cn(
              "h-11 rounded-xl border text-[13px] font-medium transition-colors disabled:opacity-50",
              f === s ? cn("border-transparent", finalTone[s]) : "bg-surface text-foreground hover:bg-surface-2",
            )}
          >
            {t(`task.status.${s}`)}
          </button>
        ))}
      </div>

      {(reasonFor || f === "not_done") && (
        <div className="mt-4">
          <Label>{t("task.whyNot")}</Label>
          <div className="flex flex-wrap gap-2">
            {me.limits.failReasons.map((r) => (
              <button
                key={r}
                type="button"
                disabled={!editable || setStatus.isPending}
                onClick={() => choose("not_done", r)}
                aria-pressed={current.reason === r}
                className={cn(
                  "h-9 rounded-full border px-3.5 text-[13px] disabled:opacity-50",
                  current.reason === r && f === "not_done" ? "border-missed bg-missed-soft text-missed" : "bg-surface",
                )}
              >
                {t(`reason.${r}` as never) || r}
              </button>
            ))}
          </div>
        </div>
      )}

      {!f || f === "partial" ? (
        <div className="mt-5">
          <Label>{t("task.progress")}</Label>
          <div className="flex gap-2">
            {me.limits.progress.map((p) => (
              <button
                key={p}
                type="button"
                disabled={!editable || setProgress.isPending}
                onClick={() =>
                  setProgress.mutate({ taskId: current.id, progress: p }, { onError: onErr, onSuccess: () => haptic("select") })
                }
                aria-pressed={current.progress === p}
                className={cn(
                  "h-10 flex-1 rounded-xl border text-[13px] tabular disabled:opacity-50",
                  current.progress === p ? "border-accent bg-accent-soft text-accent" : "bg-surface",
                )}
              >
                {t("common.percent", { n: p })}
              </button>
            ))}
          </div>
        </div>
      ) : null}

      <div className="mt-5 space-y-1 text-[12px] text-faint">
        {current.carriedDays > 0 && <p>{t("task.carried", { n: current.carriedDays })}</p>}
        {current.addedLate && <p>{t("task.addedLate")}</p>}
      </div>

      {editable && f !== "done" && (
        <Button
          variant="ghost"
          className="mt-3 w-full text-partial"
          loading={stuck.isPending}
          onClick={() =>
            stuck.mutate(current.id, {
              onSuccess: () => {
                haptic("warning");
                toast(t("today.stuckSent"));
              },
              onError: onErr,
            })
          }
        >
          <Hand />
          {t("task.stuckOnThis")}
        </Button>
      )}
    </Sheet>
  );
}

// ---- evening report

export function ReportSheet({ open, onOpenChange, today }: { open: boolean; onOpenChange: (o: boolean) => void; today: Today }) {
  const { t, errorText } = useI18n();
  const { me, team } = useTeam();
  const report = useSubmitReport(team.id, today.date);
  const [note, setNote] = useState("");
  useEffect(() => {
    if (open) setNote(today.plan?.note ?? "");
  }, [open, today.plan?.note]);
  const unmarked = today.plan?.tasks.filter((x) => !x.effectiveFinal).length ?? 0;
  const submit = () => {
    if (report.isPending) return;
    report.mutate(note.trim(), {
      onSuccess: () => {
        haptic("success");
        toast.success(t("report.saved"));
        onOpenChange(false);
      },
      onError: (e) => {
        haptic("error");
        toast.error(errorText(e));
      },
    });
  };
  const native = usePrimaryAction(open, { text: t("report.submit"), onClick: submit, loading: report.isPending });
  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      title={t("report.title")}
      description={t("report.body")}
      footer={
        native ? undefined : (
          <Button className="w-full" size="lg" onClick={submit} loading={report.isPending}>
            {t("report.submit")}
          </Button>
        )
      }
    >
      {unmarked > 0 && (
        <p className="mb-4 rounded-xl bg-partial-soft px-3 py-2 text-[13px] text-partial">{t("report.unmarked", { n: unmarked })}</p>
      )}
      <Label htmlFor="report-note">{t("report.note")}</Label>
      <Textarea
        id="report-note"
        value={note}
        onChange={(e) => setNote(e.target.value)}
        placeholder={t("report.notePlaceholder")}
        maxLength={me.limits.noteMaxLen}
        rows={4}
      />
    </Sheet>
  );
}
