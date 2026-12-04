import { LayoutGrid, MessageSquareText, Repeat2 } from "lucide-react";
import type { Task } from "@/api/types";
import { StatusMark } from "@/components/status";
import { useI18n } from "@/i18n";
import { cn } from "@/lib/utils";

/**
 * One task. The mark is its own button (quick "done"); the rest of the row opens details.
 * Pass no onToggle for read-only rows (history, owner view).
 */
export function TaskRow({ task, onToggle, onOpen, busy }: { task: Task; onToggle?: () => void; onOpen?: () => void; busy?: boolean }) {
  const { t, num } = useI18n();
  const f = task.effectiveFinal;
  const meta: string[] = [];
  if (task.progress !== null && !f) meta.push(`${t("task.progress")} ${t("common.percent", { n: task.progress })}`);
  if (f === "not_done" && task.reason) meta.push(t(`reason.${task.reason}` as never) || task.reason);
  if (f === "partial") meta.push(t("task.status.partial"));
  return (
    <div className="flex items-start gap-3 px-4 py-3 [&:not(:last-child)]:border-b">
      {onToggle ? (
        <button
          type="button"
          onClick={onToggle}
          disabled={busy}
          aria-label={f === "done" ? t("task.status.done") : t("task.setStatus")}
          className="-m-2 mt-[-6px] grid size-10 shrink-0 place-items-center rounded-full disabled:opacity-60"
        >
          <StatusMark task={task} />
        </button>
      ) : (
        <StatusMark task={task} size={20} className="mt-[3px]" />
      )}
      <button type="button" onClick={onOpen} disabled={!onOpen} className="min-w-0 flex-1 text-start disabled:cursor-default">
        <p className={cn("text-[15px] leading-7 break-words", f === "done" && "text-muted-foreground line-through decoration-faint/60")}>
          {task.important && (
            <span
              className="me-1.5 inline-block size-1.5 -translate-y-0.5 rounded-full bg-missed align-middle"
              aria-label={t("today.important")}
            />
          )}
          {task.text}
        </p>
        {(meta.length > 0 || task.carriedDays > 0 || task.ownerNote || task.itemId) && (
          <p className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[12px] text-muted-foreground">
            {meta.map((m) => (
              <span key={m}>{m}</span>
            ))}
            {task.itemId && (
              <span className="inline-flex items-center gap-1">
                <LayoutGrid className="size-3.5" aria-hidden />
                {t("board.linked")}
              </span>
            )}
            {task.carriedDays > 0 && (
              <span className="inline-flex items-center gap-1">
                <Repeat2 className="size-3.5" aria-hidden />
                {t("task.carried", { n: num(task.carriedDays) })}
              </span>
            )}
            {task.ownerNote && (
              <span className="inline-flex items-center gap-1 text-accent">
                <MessageSquareText className="size-3.5" aria-hidden />
                {t("today.ownerNote")}
              </span>
            )}
          </p>
        )}
      </button>
    </div>
  );
}
