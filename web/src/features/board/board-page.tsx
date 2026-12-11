import { useMemo, useState } from "react";
import { useSearchParams } from "react-router";
import { LayoutGrid, Plus } from "lucide-react";
import { useBoard } from "@/api/hooks";
import type { Item, ItemStatus } from "@/api/types";
import { useTeam } from "@/app/team";
import { PageHeader } from "@/components/page";
import { EmptyState, ErrorState, ListSkeleton } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Segmented } from "@/components/ui/segmented";
import { useI18n } from "@/i18n";
import { store, cn } from "@/lib/utils";
import { BoardTabs } from "./board-tabs";
import { ItemCard } from "./item-card";
import { ItemForm } from "./item-form";
import { ItemSheet } from "./item-sheet";

const COLUMNS: ItemStatus[] = ["todo", "doing", "review", "done"];
type Filter = "all" | "mine" | "open";

export function BoardPage() {
  const { t, num } = useI18n();
  const { team } = useTeam();
  const q = useBoard(team.id);
  const [params, setParams] = useSearchParams();
  const col = (COLUMNS.includes(params.get("col") as ItemStatus) ? params.get("col") : "todo") as ItemStatus;
  const [filter, setFilterState] = useState<Filter>(() => (store.get("boardFilter") as Filter) || "all");
  const [selected, setSelected] = useState<Item | null>(null);
  const [form, setForm] = useState<{ open: boolean; item?: Item }>({ open: false });

  const setFilter = (f: Filter) => {
    store.set("boardFilter", f);
    setFilterState(f);
  };
  const setCol = (c: ItemStatus) => setParams((p) => (p.set("col", c), p), { replace: true });

  const b = q.data;
  const visible = useMemo(() => {
    if (!b) return [];
    return b.items.filter((it) => (filter === "mine" ? it.assigneeId === b.me : filter === "open" ? !it.assigneeId : true));
  }, [b, filter]);
  const counts = useMemo(() => Object.fromEntries(COLUMNS.map((c) => [c, visible.filter((it) => it.status === c).length])), [visible]);
  const items = visible.filter((it) => it.status === col);

  return (
    <>
      <PageHeader
        title={t("board.title")}
        action={
          b?.canManage ? (
            <Button size="sm" onClick={() => setForm({ open: true })}>
              <Plus />
              {t("board.new")}
            </Button>
          ) : null
        }
      />
      <BoardTabs />
      {q.isPending ? (
        <ListSkeleton />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => q.refetch()} />
      ) : (
        <>
          <Segmented<Filter>
            label={t("board.title")}
            value={filter}
            onChange={setFilter}
            options={(["all", "mine", "open"] as const).map((f) => ({ value: f, label: t(`board.filter.${f}`) }))}
          />
          <div role="tablist" className="mt-3 -mx-4 flex gap-2 overflow-x-auto px-4 pb-1 [scrollbar-width:none]">
            {COLUMNS.map((c) => (
              <button
                key={c}
                type="button"
                role="tab"
                aria-selected={c === col}
                onClick={() => setCol(c)}
                className={cn(
                  "inline-flex h-9 shrink-0 items-center gap-1.5 rounded-full border px-3.5 text-[13px] font-medium transition-colors",
                  c === col ? "border-foreground bg-foreground text-background" : "bg-surface text-muted-foreground",
                )}
              >
                {t(`board.status.${c}`)}
                <span className={cn("tabular rounded-full px-1.5 text-[11px] leading-5", c === col ? "bg-background/20" : "bg-surface-2")}>
                  {num(counts[c] ?? 0)}
                </span>
              </button>
            ))}
          </div>

          <div className="mt-4 space-y-2.5 animate-[rise_200ms_ease-out]" key={col + filter}>
            {items.length === 0 ? (
              b!.items.length === 0 && b!.canManage ? (
                <EmptyState
                  icon={<LayoutGrid />}
                  title={t("board.emptyOwner")}
                  action={
                    <Button onClick={() => setForm({ open: true })}>
                      <Plus />
                      {t("board.new")}
                    </Button>
                  }
                />
              ) : (
                <p className="rounded-2xl border border-dashed px-4 py-8 text-center text-[14px] text-muted-foreground">
                  {t(`board.empty.${col}`)}
                </p>
              )
            ) : (
              items.map((it) => <ItemCard key={it.id} item={it} me={b!.me} onOpen={() => setSelected(it)} />)
            )}
            {col === "done" && <p className="px-1 pt-1 text-[12px] text-faint">{t("board.doneWindow")}</p>}
          </div>

          <ItemSheet
            item={selected}
            board={b!}
            onOpenChange={(o) => !o && setSelected(null)}
            onEdit={(it) => {
              setSelected(null);
              setForm({ open: true, item: it });
            }}
          />
          <ItemForm open={form.open} item={form.item} board={b!} onOpenChange={(o) => setForm((f) => ({ ...f, open: o }))} />
        </>
      )}
    </>
  );
}
