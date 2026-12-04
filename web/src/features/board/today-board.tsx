import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Check, LayoutGrid } from "lucide-react";
import { useAddItemsToPlan, useBoard } from "@/api/hooks";
import type { Today } from "@/api/types";
import { usePrimaryAction } from "@/app/navigation";
import { useTeam } from "@/app/team";
import { Button } from "@/components/ui/button";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { haptic } from "@/lib/telegram";
import { cn } from "@/lib/utils";

/** Today: the member's open board tasks that are not in today's plan yet, one tap to add them. */
export function TodayBoard({ today }: { today: Today }) {
  const { t, errorText } = useI18n();
  const { team } = useTeam();
  const board = useBoard(team.id);
  const add = useAddItemsToPlan(team.id);
  const [open, setOpen] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);

  const inPlan = new Set((today.plan?.tasks ?? []).map((x) => x.itemId).filter(Boolean));
  const mine = (board.data?.items ?? []).filter((it) => it.assigneeId === board.data?.me && it.status !== "done" && !inPlan.has(it.id));
  useEffect(() => {
    if (open) setPicked(mine.map((it) => it.id));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const submit = () => {
    if (picked.length === 0 || add.isPending) return;
    add.mutate(picked, {
      onSuccess: () => {
        haptic("success");
        toast.success(t("board.added"));
        setOpen(false);
      },
      onError: (e) => toast.error(errorText(e)),
    });
  };
  const native = usePrimaryAction(open, {
    text: t("board.addToday"),
    onClick: submit,
    disabled: picked.length === 0,
    loading: add.isPending,
  });
  if (mine.length === 0) return null;

  return (
    <>
      <div className="mt-4 flex items-center gap-3 rounded-2xl border border-dashed border-input bg-surface px-4 py-3">
        <LayoutGrid className="size-5 shrink-0 text-accent" />
        <p className="min-w-0 flex-1 text-[14px]">{t("board.forToday", { n: mine.length })}</p>
        <Button size="sm" variant="quiet" onClick={() => setOpen(true)}>
          {t("board.addToday")}
        </Button>
      </div>
      <Sheet
        open={open}
        onOpenChange={setOpen}
        title={t("board.addTodayTitle")}
        description={t("board.addTodayHint")}
        footer={
          native ? undefined : (
            <Button className="w-full" size="lg" disabled={picked.length === 0} loading={add.isPending} onClick={submit}>
              {t("board.addToday")}
            </Button>
          )
        }
      >
        <div className="overflow-hidden rounded-2xl border">
          {mine.map((it) => {
            const on = picked.includes(it.id);
            return (
              <button
                key={it.id}
                type="button"
                aria-pressed={on}
                onClick={() => setPicked((p) => (on ? p.filter((x) => x !== it.id) : [...p, it.id]))}
                className="flex w-full items-center gap-3 px-4 py-3 text-start [&:not(:last-child)]:border-b"
              >
                <span
                  className={cn(
                    "grid size-5 shrink-0 place-items-center rounded-md border-2",
                    on ? "border-accent bg-accent text-accent-foreground" : "border-input",
                  )}
                >
                  {on && <Check className="size-3.5" strokeWidth={3} />}
                </span>
                <span className="min-w-0 flex-1 text-[15px] leading-6">{it.title}</span>
                {it.priority !== "normal" && (
                  <span className={cn("shrink-0 text-[11px] font-medium", it.priority === "urgent" ? "text-missed" : "text-partial")}>
                    {t(`board.priority.${it.priority}`)}
                  </span>
                )}
              </button>
            );
          })}
        </div>
      </Sheet>
    </>
  );
}
