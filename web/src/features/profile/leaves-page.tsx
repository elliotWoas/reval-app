import { useState } from "react";
import { toast } from "sonner";
import { Palmtree, Plus } from "lucide-react";
import { useCancelLeave, useLeaves, useRequestLeave } from "@/api/hooks";
import type { Leaves } from "@/api/types";
import { usePrimaryAction } from "@/app/navigation";
import { useTeam } from "@/app/team";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Pill } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Label, Textarea } from "@/components/ui/field";
import { Group, Row, Section } from "@/components/ui/group";
import { Segmented } from "@/components/ui/segmented";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { dayLabel, dayOfMonth, weekdayShort } from "@/lib/dates";
import { cn } from "@/lib/utils";

export function LeavesPage() {
  const { t } = useI18n();
  const { team } = useTeam();
  const q = useLeaves(team.id);
  const [open, setOpen] = useState(false);
  return (
    <>
      <PageHeader
        title={t("leave.title")}
        back
        action={
          q.data && q.data.selectable.length > 0 && q.data.upcoming.length > 0 ? (
            <Button size="sm" onClick={() => setOpen(true)}>
              <Plus />
              {t("leave.request")}
            </Button>
          ) : null
        }
      />
      {q.isPending ? (
        <ListSkeleton rows={2} />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <LeaveList data={q.data} onRequest={() => setOpen(true)} />
      )}
      {q.data && <RequestSheet open={open} onOpenChange={setOpen} data={q.data} />}
    </>
  );
}

function LeaveList({ data, onRequest }: { data: Leaves; onRequest: () => void }) {
  const { t, locale, errorText } = useI18n();
  const { team } = useTeam();
  const cancel = useCancelLeave(team.id);
  if (data.upcoming.length === 0)
    return (
      <EmptyState
        icon={<Palmtree />}
        title={t("leave.none")}
        action={data.selectable.length > 0 ? <Button onClick={onRequest}>{t("leave.request")}</Button> : null}
      />
    );
  return (
    <Section title={t("leave.upcoming")} hint={data.approvalRequired ? t("leave.approvalNote") : undefined} className="mt-0">
      <Group>
        {data.upcoming.map((l) => (
          <Row key={l.date}>
            <div className="min-w-0 flex-1">
              <p className="text-[15px] font-medium">{dayLabel(l.date, locale, { weekday: true })}</p>
              <p className="text-[12px] text-muted-foreground">
                {l.half ? t("leave.half") : t("leave.full")}
                {l.note ? t("common.sep") + l.note : ""}
              </p>
            </div>
            <Pill className={l.status === "approved" ? "bg-done-soft text-done" : "bg-surface-2 text-muted-foreground"}>
              {data.approvalRequired && l.status === "registered" ? t("leave.statusPending") : t(`leave.status.${l.status}`)}
            </Pill>
            <Button
              size="sm"
              variant="ghost"
              className="text-missed"
              disabled={cancel.isPending && cancel.variables === l.date}
              onClick={() =>
                cancel.mutate(l.date, {
                  onSuccess: () => toast(t("leave.cancelled")),
                  onError: (e) => toast.error(errorText(e)),
                })
              }
            >
              {t("leave.cancel")}
            </Button>
          </Row>
        ))}
      </Group>
    </Section>
  );
}

function RequestSheet({ open, onOpenChange, data }: { open: boolean; onOpenChange: (o: boolean) => void; data: Leaves }) {
  const { t, locale, num, errorText } = useI18n();
  const { me, team } = useTeam();
  const req = useRequestLeave(team.id);
  const [dates, setDates] = useState<string[]>([]);
  const [half, setHalf] = useState<"full" | "half">("full");
  const [note, setNote] = useState("");
  const taken = new Set(data.upcoming.map((l) => l.date));
  const submit = () => {
    if (dates.length === 0 || req.isPending) return;
    req.mutate(
      { dates, half: half === "half", note: note.trim() },
      {
        onSuccess: () => {
          toast.success(t("leave.submitted"));
          setDates([]);
          setNote("");
          onOpenChange(false);
        },
        onError: (e) => toast.error(errorText(e)),
      },
    );
  };
  const native = usePrimaryAction(open, { text: t("leave.submit"), onClick: submit, disabled: dates.length === 0, loading: req.isPending });
  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      title={t("leave.request")}
      description={data.approvalRequired ? t("leave.approvalNote") : undefined}
      footer={
        native ? undefined : (
          <Button className="w-full" size="lg" disabled={dates.length === 0} loading={req.isPending} onClick={submit}>
            {t("leave.submit")}
          </Button>
        )
      }
    >
      <Label>{t("leave.pickDays")}</Label>
      <div className="grid grid-cols-5 gap-2">
        {data.selectable.map((d) => {
          const on = dates.includes(d);
          const off = taken.has(d);
          return (
            <button
              key={d}
              type="button"
              disabled={off}
              aria-pressed={on}
              aria-label={dayLabel(d, locale, { weekday: true })}
              onClick={() => setDates((x) => (on ? x.filter((y) => y !== d) : [...x, d]))}
              className={cn(
                "flex h-14 flex-col items-center justify-center rounded-xl border text-[11px] leading-4 disabled:opacity-35",
                on ? "border-accent bg-accent-soft text-accent" : "bg-surface",
              )}
            >
              <span className="text-faint">{weekdayShort(d, locale)}</span>
              <span className="text-[16px] font-semibold tabular">{num(dayOfMonth(d, locale))}</span>
            </button>
          );
        })}
      </div>
      <div className="mt-4">
        <Segmented
          label={t("leave.full")}
          value={half}
          onChange={setHalf}
          options={[
            { value: "full", label: t("leave.full") },
            { value: "half", label: t("leave.half") },
          ]}
        />
      </div>
      <div className="mt-4">
        <Label htmlFor="leave-note">{t("leave.note")}</Label>
        <Textarea
          id="leave-note"
          rows={2}
          className="min-h-20"
          value={note}
          maxLength={me.limits.noteMaxLen}
          onChange={(e) => setNote(e.target.value)}
        />
      </div>
    </Sheet>
  );
}
