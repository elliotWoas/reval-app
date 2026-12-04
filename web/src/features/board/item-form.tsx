import { useEffect, useState } from "react";
import { toast } from "sonner";
import { useCreateItem, useUpdateItem } from "@/api/hooks";
import type { Board, Item, ItemInput, Priority, Size } from "@/api/types";
import { usePrimaryAction } from "@/app/navigation";
import { useTeam } from "@/app/team";
import { Button } from "@/components/ui/button";
import { Input, Label, Textarea } from "@/components/ui/field";
import { Segmented } from "@/components/ui/segmented";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { haptic } from "@/lib/telegram";
import { Chips, withCurrent } from "@/components/ui/chips";

const empty: ItemInput = {
  title: "",
  description: "",
  checklist: [],
  priority: "normal",
  size: "",
  pickDays: 0,
  doneDays: 0,
  points: 0,
  assigneeId: "",
};

// Suggested windows (days) and the points scale. 0 means no limit / no points.
const PICK_DAYS = [0, 1, 2, 3, 7];
const DONE_DAYS = [0, 1, 3, 7, 14];
const POINTS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10];

function fromItem(it: Item): ItemInput {
  return {
    title: it.title,
    description: it.description ?? "",
    checklist: it.checklist.map((c) => c.text),
    priority: it.priority,
    size: (it.size ?? "") as Size,
    pickDays: it.pickDays,
    doneDays: it.doneDays,
    points: it.points,
    assigneeId: it.assigneeId ?? "",
  };
}

/** Create or edit a board item (owner only; the server enforces it). */
export function ItemForm({
  open,
  onOpenChange,
  board,
  item,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  board: Board;
  item?: Item;
}) {
  const { t, num, errorText } = useI18n();
  const { team } = useTeam();
  const create = useCreateItem(team.id);
  const update = useUpdateItem(team.id);
  const [v, setV] = useState<ItemInput>(empty);
  const [checklist, setChecklist] = useState("");
  useEffect(() => {
    if (!open) return;
    const init = item ? fromItem(item) : empty;
    setV(init);
    setChecklist(init.checklist.join("\n"));
  }, [open, item]);

  const set = <K extends keyof ItemInput>(k: K, val: ItemInput[K]) => setV((x) => ({ ...x, [k]: val }));
  const pending = create.isPending || update.isPending;
  const valid = v.title.trim().length > 0;
  const submit = () => {
    if (!valid || pending) return;
    const input = {
      ...v,
      checklist: checklist
        .split("\n")
        .map((l) => l.trim())
        .filter(Boolean),
    };
    const done = {
      onSuccess: () => {
        haptic("success");
        toast.success(item ? t("board.saved") : t("board.created"));
        onOpenChange(false);
      },
      onError: (e: unknown) => {
        haptic("error");
        toast.error(errorText(e));
      },
    };
    if (item) update.mutate({ id: item.id, input }, done);
    else create.mutate(input, done);
  };
  const label = item ? t("board.save") : t("board.create");
  const native = usePrimaryAction(open, { text: label, onClick: submit, disabled: !valid, loading: pending });

  // windows read in the units people think in: "3 days", "1 week"
  const windowLabel = (n: number) =>
    n === 0 ? t("board.noLimit") : n === 7 ? t("board.week") : n % 7 === 0 ? t("board.weeks", { n: n / 7 }) : t("board.days", { n });
  const windowChips = (values: number[], current: number) => withCurrent(values, current).map((n) => ({ value: n, label: windowLabel(n) }));

  return (
    <Sheet
      open={open}
      onOpenChange={onOpenChange}
      title={item ? t("board.edit") : t("board.new")}
      footer={
        native ? undefined : (
          <Button className="w-full" size="lg" disabled={!valid} loading={pending} onClick={submit}>
            {label}
          </Button>
        )
      }
    >
      <div className="space-y-4">
        <div>
          <Label htmlFor="it-title">{t("board.titleLabel")}</Label>
          <Input id="it-title" autoFocus={!item} value={v.title} maxLength={200} onChange={(e) => set("title", e.target.value)} />
        </div>
        <div>
          <Label>{t("board.priority")}</Label>
          <Segmented<Priority>
            label={t("board.priority")}
            value={v.priority}
            onChange={(p) => set("priority", p)}
            options={(["normal", "high", "urgent"] as const).map((p) => ({ value: p, label: t(`board.priority.${p}`) }))}
          />
        </div>
        <div>
          <Label htmlFor="it-assignee">{t("board.assignee")}</Label>
          <select
            id="it-assignee"
            value={v.assigneeId}
            onChange={(e) => set("assigneeId", e.target.value)}
            className="h-11 w-full rounded-xl border border-input bg-surface px-3 text-[15px] text-foreground focus:border-accent focus:outline-none"
          >
            <option value="">{t("board.nobody")}</option>
            {board.members.map((m) => (
              <option key={m.membershipId} value={m.membershipId}>
                {m.displayName}
              </option>
            ))}
          </select>
        </div>
        {!v.assigneeId && (
          <div>
            <Label>{t("board.pickWindow")}</Label>
            <Chips
              label={t("board.pickWindow")}
              value={v.pickDays}
              onChange={(n) => set("pickDays", n)}
              options={windowChips(PICK_DAYS, v.pickDays)}
            />
            <p className="mt-1.5 text-[12px] text-faint">{t("board.pickWindowHint")}</p>
          </div>
        )}
        <div>
          <Label>{t("board.doneWindow2")}</Label>
          <Chips
            label={t("board.doneWindow2")}
            value={v.doneDays}
            onChange={(n) => set("doneDays", n)}
            options={windowChips(DONE_DAYS, v.doneDays)}
          />
          <p className="mt-1.5 text-[12px] text-faint">{t("board.doneWindowHint")}</p>
        </div>
        <div>
          <Label>{t("board.pointsLabel")}</Label>
          <Chips
            label={t("board.pointsLabel")}
            value={v.points}
            onChange={(n) => set("points", n)}
            options={POINTS.map((n) => ({ value: n, label: n === 0 ? t("board.noPoints") : num(n) }))}
          />
        </div>
        <div>
          <Label>{t("board.size")}</Label>
          <Segmented<Size>
            label={t("board.size")}
            value={v.size}
            onChange={(s) => set("size", s)}
            options={(["", "s", "m", "l"] as const).map((s) => ({ value: s, label: t(s ? `board.size.${s}` : "board.size.none") }))}
          />
        </div>
        <div>
          <Label htmlFor="it-desc">{t("board.description")}</Label>
          <Textarea
            id="it-desc"
            rows={3}
            className="min-h-20"
            maxLength={2000}
            value={v.description}
            onChange={(e) => set("description", e.target.value)}
          />
        </div>
        <div>
          <Label htmlFor="it-check">{t("board.checklist")}</Label>
          <Textarea id="it-check" rows={3} className="min-h-20" value={checklist} onChange={(e) => setChecklist(e.target.value)} />
          <p className="mt-1.5 text-[12px] text-faint">{t("board.checklistHint")}</p>
        </div>
      </div>
    </Sheet>
  );
}
