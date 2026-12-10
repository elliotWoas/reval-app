import { CalendarClock, ListChecks, Star, UserRound } from "lucide-react";
import type { Item } from "@/api/types";
import { useTeam } from "@/app/team";
import { useI18n } from "@/i18n";
import { shortDay } from "@/lib/dates";
import { cn } from "@/lib/utils";

export const priorityTone: Record<Item["priority"], string> = {
  urgent: "bg-missed",
  high: "bg-partial",
  normal: "bg-transparent",
};

/** The date that matters next: the due date once someone has it, the pick-up date while open. */
export function deadline(it: Item): string | undefined {
  return it.assigneeId ? it.dueDate : it.pickBy;
}

/** The current deadline has passed without an on-time delivery. */
export function isOverdue(it: Item, today: string) {
  const d = deadline(it);
  return !!d && it.status !== "done" && it.onTime !== true && d < today;
}

/** A board item in a list. The coloured edge marks priority; open items say so in place of an owner. */
export function ItemCard({ item, me, onOpen }: { item: Item; me: string; onOpen: () => void }) {
  const { t, locale, num } = useI18n();
  const { team } = useTeam();
  const [done, total] = [item.checklist.filter((c) => c.done).length, item.checklist.length];
  const overdue = isOverdue(item, team.today);
  return (
    <button
      type="button"
      onClick={onOpen}
      className="relative flex w-full flex-col gap-2 overflow-hidden rounded-2xl border bg-surface py-3 ps-4 pe-3 text-start transition-colors hover:bg-surface-2/60 active:bg-surface-2"
    >
      <span className={cn("absolute inset-y-0 start-0 w-1", priorityTone[item.priority])} aria-hidden />
      <span className="flex items-start gap-2">
        <span
          className={cn(
            "min-w-0 flex-1 text-[15px] leading-6",
            item.status === "done" && "text-muted-foreground line-through decoration-faint/60",
          )}
        >
          {item.title}
        </span>
        {item.priority !== "normal" && (
          <span
            className={cn(
              "mt-0.5 shrink-0 rounded-full px-2 text-[11px] leading-5 font-medium",
              item.priority === "urgent" ? "bg-missed-soft text-missed" : "bg-partial-soft text-partial",
            )}
          >
            {t(`board.priority.${item.priority}`)}
          </span>
        )}
      </span>
      <span className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-muted-foreground">
        {item.assigneeId ? (
          <span className={cn("inline-flex items-center gap-1", item.assigneeId === me && "font-medium text-accent")}>
            <UserRound className="size-3.5" aria-hidden />
            {item.assigneeName}
          </span>
        ) : (
          <span className="rounded-full border border-dashed border-accent/60 px-2 leading-5 text-accent">{t("board.filter.open")}</span>
        )}
        {deadline(item) && item.status !== "done" && (
          <span className={cn("inline-flex items-center gap-1", overdue && "font-medium text-missed")}>
            <CalendarClock className="size-3.5" aria-hidden />
            {item.assigneeId ? "" : t("board.pickBy") + " "}
            {shortDay(deadline(item)!, locale)}
          </span>
        )}
        {item.points > 0 && (
          <span className="inline-flex items-center gap-1 tabular">
            <Star className={cn("size-3.5", item.awarded !== undefined && "fill-partial text-partial")} aria-hidden />
            {item.awarded !== undefined ? t("board.pointsOf", { n: item.awarded, max: item.points }) : num(item.points)}
          </span>
        )}
        {total > 0 && (
          <span className="inline-flex items-center gap-1 tabular">
            <ListChecks className="size-3.5" aria-hidden />
            {num(done)}/{num(total)}
          </span>
        )}
        {item.size && <span>{t(`board.size.${item.size}`)}</span>}
      </span>
    </button>
  );
}
