import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Check, CalendarPlus, Hand, Pencil, Star, Trash2, Undo2 } from "lucide-react";
import { useAddItemsToPlan, useItemAction, useToday, type ItemActionInput } from "@/api/hooks";
import type { Board, Item, ItemStatus } from "@/api/types";
import { useTeam } from "@/app/team";
import { Pill } from "@/components/status";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/field";
import { Sheet } from "@/components/ui/sheet";
import { useI18n, type Key } from "@/i18n";
import { dayLabel } from "@/lib/dates";
import { haptic } from "@/lib/telegram";
import { cn } from "@/lib/utils";
import { isOverdue } from "./item-card";

const statusTone: Record<ItemStatus, string> = {
  todo: "bg-surface-2 text-muted-foreground",
  doing: "bg-accent-soft text-accent",
  review: "bg-partial-soft text-partial",
  done: "bg-done-soft text-done",
};

/** One item: details, checklist and the actions the caller is allowed to take. */
export function ItemSheet({
  item,
  board,
  onOpenChange,
  onEdit,
}: {
  item: Item | null;
  board: Board;
  onOpenChange: (o: boolean) => void;
  onEdit: (it: Item) => void;
}) {
  const { t, locale, num, errorText } = useI18n();
  const { team } = useTeam();
  const act = useItemAction(team.id);
  const addToday = useAddItemsToPlan(team.id);
  const today = useToday(team.id);
  const [confirmArchive, setConfirmArchive] = useState(false);
  useEffect(() => setConfirmArchive(false), [item?.id]);

  // keep the sheet on the fresh copy after each change
  const it = item ? (board.items.find((x) => x.id === item.id) ?? null) : null;
  if (!it)
    return (
      <Sheet open={false} onOpenChange={onOpenChange} title="">
        {null}
      </Sheet>
    );

  const mine = it.assigneeId === board.me;
  const owner = board.canManage;
  const canWork = mine || owner;
  const isOpen = it.status !== "done";
  const scored = it.points > 0;
  const canApprove = owner && scored && !!it.assigneeId && it.awarded === undefined && (it.status === "review" || it.status === "done");
  const inPlan = !!today.data?.plan?.tasks.some((x) => x.itemId === it.id);
  const canPlan =
    mine &&
    isOpen &&
    !inPlan &&
    !!today.data?.workDay &&
    !today.data.onLeave &&
    today.data.participates &&
    today.data.window.reportAccepted;

  const run = (v: ItemActionInput, okKey?: Key, close = false) =>
    act.mutate(v, {
      onSuccess: () => {
        haptic(v.action === "award" || (v.action === "move" && v.status === "done") ? "success" : "select");
        if (okKey) toast.success(t(okKey));
        if (close) onOpenChange(false);
      },
      onError: (e) => {
        haptic("error");
        toast.error(errorText(e));
      },
    });
  const move = (status: ItemStatus) => run({ id: it.id, action: "move", status }, "board.moved");

  const [done, total] = [it.checklist.filter((c) => c.done).length, it.checklist.length];

  return (
    <Sheet open onOpenChange={onOpenChange} title={it.title}>
      <div className="mb-4 flex flex-wrap gap-2">
        <Pill className={statusTone[it.status]}>{t(`board.status.${it.status}`)}</Pill>
        {it.priority !== "normal" && (
          <Pill className={it.priority === "urgent" ? "bg-missed-soft text-missed" : "bg-partial-soft text-partial"}>
            {t(`board.priority.${it.priority}`)}
          </Pill>
        )}
        {it.size && <Pill className="bg-surface-2 text-muted-foreground">{t(`board.size.${it.size}`)}</Pill>}
        {inPlan && <Pill className="bg-accent-soft text-accent">{t("board.inPlan")}</Pill>}
      </div>

      <dl className="mb-4 space-y-2 text-[14px]">
        <div className="flex gap-3">
          <dt className="w-20 shrink-0 text-muted-foreground">{t("board.assignee")}</dt>
          <dd className={cn(!it.assigneeId && "text-accent")}>{it.assigneeName || t("board.unassigned")}</dd>
        </div>
        {!it.assigneeId && it.pickBy && isOpen && (
          <Fact label={t("board.pickBy")} late={isOverdue(it, team.today)}>
            {dayLabel(it.pickBy, locale, { weekday: true })}
          </Fact>
        )}
        {it.dueDate ? (
          <Fact label={t("board.due")} late={!!it.assigneeId && isOverdue(it, team.today)}>
            {dayLabel(it.dueDate, locale, { weekday: true })}
            {it.onTime !== undefined && (
              <span className={cn("ms-2 text-[12px]", it.onTime ? "text-done" : "text-missed")}>
                {it.onTime ? t("board.onTime") : t("board.late")}
              </span>
            )}
          </Fact>
        ) : (
          it.doneDays > 0 && <Fact label={t("board.due")}>{t("board.dueAfterPick", { n: it.doneDays })}</Fact>
        )}
        {it.points > 0 && (
          <Fact label={t("board.pointsLabel")}>
            {it.awarded !== undefined ? t("board.pointsOf", { n: it.awarded, max: it.points }) : t("board.pointsUpTo", { max: it.points })}
          </Fact>
        )}
      </dl>

      {it.description && (
        <p className="mb-4 rounded-xl bg-surface-2 px-3.5 py-2.5 text-[14px] leading-6 whitespace-pre-wrap">{it.description}</p>
      )}

      {total > 0 && (
        <div className="mb-4">
          <Label>
            {t("board.checklist")}{" "}
            <span className="tabular">
              ({num(done)}/{num(total)})
            </span>
          </Label>
          <div className="overflow-hidden rounded-2xl border">
            {it.checklist.map((c, i) => (
              <button
                key={i}
                type="button"
                disabled={!canWork || act.isPending}
                onClick={() => run({ id: it.id, action: "check", index: i, done: !c.done })}
                aria-pressed={c.done}
                className="flex w-full items-center gap-3 px-3.5 py-2.5 text-start text-[14px] disabled:cursor-default [&:not(:last-child)]:border-b"
              >
                <span
                  className={cn(
                    "grid size-5 shrink-0 place-items-center rounded-md border-2",
                    c.done ? "border-done bg-done text-white" : "border-input",
                  )}
                >
                  {c.done && <Check className="size-3.5" strokeWidth={3} />}
                </span>
                <span className={cn(c.done && "text-muted-foreground line-through")}>{c.text}</span>
              </button>
            ))}
          </div>
        </div>
      )}

      <div className="space-y-2">
        {canApprove && (
          <div className="space-y-2">
            <Button
              className="w-full"
              loading={act.isPending}
              disabled={done !== total}
              onClick={() => run({ id: it.id, action: "award", auto: true }, "board.awarded")}
            >
              <Star />
              {t("board.award")}
            </Button>
            <p className="text-[12px] text-muted-foreground">{done !== total ? t("error.item_award_checklist") : t("board.awardHint")}</p>
          </div>
        )}
        {!it.assigneeId && isOpen && (
          <Button className="w-full" size="lg" loading={act.isPending} onClick={() => run({ id: it.id, action: "pick" }, "board.picked")}>
            <Hand />
            {t("board.pick")}
          </Button>
        )}
        {canPlan && (
          <Button
            className="w-full"
            variant="secondary"
            loading={addToday.isPending}
            onClick={() =>
              addToday.mutate([it.id], {
                onSuccess: () => toast.success(t("board.added")),
                onError: (e) => toast.error(errorText(e)),
              })
            }
          >
            <CalendarPlus />
            {t("board.addToday")}
          </Button>
        )}
        {canWork && it.assigneeId && (
          <div className="grid grid-cols-2 gap-2">
            {it.status === "todo" && (
              <Button className="col-span-2" onClick={() => move("doing")} loading={act.isPending}>
                {t("board.start")}
              </Button>
            )}
            {it.status === "doing" && (
              <>
                <Button
                  className={cn(scored && "col-span-2")}
                  variant="secondary"
                  onClick={() => move("review")}
                  disabled={act.isPending || (scored && done !== total)}
                >
                  {t("board.toReview")}
                </Button>
                {scored && done !== total && <p className="col-span-2 text-[12px] text-muted-foreground">{t("board.reviewChecklist")}</p>}
                {!scored && (
                  <Button onClick={() => move("done")} disabled={act.isPending}>
                    {t("board.toDone")}
                  </Button>
                )}
              </>
            )}
            {it.status === "review" && (
              <>
                <Button className={cn(scored && "col-span-2")} variant="secondary" onClick={() => move("doing")} disabled={act.isPending}>
                  {t("board.backToDoing")}
                </Button>
                {!scored && (
                  <Button onClick={() => move("done")} disabled={act.isPending}>
                    {t("board.toDone")}
                  </Button>
                )}
              </>
            )}
            {it.status === "done" && (
              <Button className="col-span-2" variant="secondary" onClick={() => move("doing")} disabled={act.isPending}>
                {t("board.reopen")}
              </Button>
            )}
          </div>
        )}
        {mine && isOpen && (
          <Button
            className="w-full"
            variant="ghost"
            onClick={() => run({ id: it.id, action: "release" }, "board.released")}
            disabled={act.isPending}
          >
            <Undo2 />
            {t("board.release")}
          </Button>
        )}
        {owner && (
          <div className="flex gap-2 border-t pt-3">
            <Button className="flex-1" variant="outline" onClick={() => onEdit(it)}>
              <Pencil />
              {t("board.edit")}
            </Button>
            <Button
              className="flex-1"
              variant={confirmArchive ? "danger" : "ghost"}
              disabled={act.isPending}
              onClick={() => (confirmArchive ? run({ id: it.id, action: "archive" }, "board.archived", true) : setConfirmArchive(true))}
            >
              <Trash2 />
              {confirmArchive ? t("board.archiveConfirm") : t("board.archive")}
            </Button>
          </div>
        )}
      </div>
    </Sheet>
  );
}

/** One labelled line of the item's facts; "late" marks a missed deadline. */
function Fact({ label, late, children }: { label: string; late?: boolean; children: React.ReactNode }) {
  const { t } = useI18n();
  return (
    <div className="flex gap-3">
      <dt className="w-20 shrink-0 text-muted-foreground">{label}</dt>
      <dd className={cn(late && "font-medium text-missed")}>
        {children}
        {late ? t("common.sep") + t("board.overdue") : ""}
      </dd>
    </div>
  );
}
