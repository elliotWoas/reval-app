import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { useAdminMembers, useSaveWeekTemplate, useWeekTemplate } from "@/api/hooks";
import type { Member, WeekGoal } from "@/api/types";
import { ErrorState, ListSkeleton } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Input, Label, Textarea } from "@/components/ui/field";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { weekdayName } from "@/lib/dates";

const emptyGoal: WeekGoal = {
  title: "",
  group: "",
  criteria: "",
  ownerId: "",
  ownerName: "",
  reviewerId: "",
  reviewerName: "",
  target: 1,
  dueDay: 6,
  points: 0,
};
const selectClass = "h-11 w-full rounded-xl border border-input bg-surface px-3 text-sm text-foreground";

export function WeekTemplate({ team, close }: { team: string; close: () => void }) {
  const { t } = useI18n();
  const template = useWeekTemplate(team);
  const members = useAdminMembers(team, true);
  return (
    <Sheet open onOpenChange={close} title={t("weekBoard.template")} description={t("weekBoard.templateHelp")}>
      {template.isError || members.isError ? (
        <ErrorState
          error={template.error ?? members.error}
          onRetry={() => {
            void template.refetch();
            void members.refetch();
          }}
        />
      ) : template.isPending || members.isPending ? (
        <ListSkeleton rows={1} />
      ) : (
        <TemplateForm
          key={template.data?.revision ?? 0}
          team={team}
          members={members.data}
          revision={template.data?.revision ?? 0}
          initial={template.data?.goals ?? []}
          close={close}
          reload={() => void template.refetch()}
        />
      )}
    </Sheet>
  );
}

function TemplateForm({
  team,
  members,
  revision,
  initial,
  close,
  reload,
}: {
  team: string;
  members: Member[];
  revision: number;
  initial: WeekGoal[];
  close: () => void;
  reload: () => void;
}) {
  const { t, locale, num, errorText } = useI18n();
  const [goals, setGoals] = useState(initial);
  const save = useSaveWeekTemplate(team);
  const update = (index: number, patch: Partial<WeekGoal>) => setGoals((all) => all.map((g, i) => (i === index ? { ...g, ...patch } : g)));
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        save.mutate(
          { revision, goals },
          {
            onSuccess: () => {
              toast.success(t("weekBoard.saved"));
              close();
            },
          },
        );
      }}
    >
      {goals.map((goal, i) => (
        <fieldset key={i} disabled={save.isPending} className="space-y-3 rounded-2xl border p-3">
          <div className="flex items-center justify-between">
            <p className="font-medium">{goal.title || t("weekBoard.goalNumber", { n: i + 1 })}</p>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label={`${t("weekBoard.removeGoal")} ${num(i + 1)}`}
              onClick={() => setGoals((all) => all.filter((_, n) => n !== i))}
            >
              <Trash2 />
            </Button>
          </div>
          <div className="grid grid-cols-2 gap-3">
            {(
              [
                ["title", "weekBoard.goal", 120],
                ["group", "weekBoard.group", 60],
              ] as const
            ).map(([field, label, max]) => (
              <Label key={field}>
                {t(label)}
                <Input
                  className="mt-1"
                  required
                  maxLength={max}
                  value={goal[field]}
                  onChange={(e) => update(i, { [field]: e.target.value })}
                />
              </Label>
            ))}
          </div>
          <Label>
            {t("weekBoard.criteria")}
            <Textarea
              className="mt-1 min-h-16"
              required
              maxLength={500}
              value={goal.criteria}
              onChange={(e) => update(i, { criteria: e.target.value })}
            />
          </Label>
          <div className="grid grid-cols-2 gap-3">
            {(
              [
                ["ownerId", "weekBoard.owner"],
                ["reviewerId", "weekBoard.reviewer"],
              ] as const
            ).map(([field, label]) => (
              <Label key={field}>
                {t(label)}
                <select
                  className={`${selectClass} mt-1`}
                  required
                  value={goal[field]}
                  onChange={(e) => update(i, { [field]: e.target.value })}
                >
                  <option value="">{t("weekBoard.selectMember")}</option>
                  {members
                    .filter((m) => m.membershipId !== (field === "ownerId" ? goal.reviewerId : goal.ownerId))
                    .map((m) => (
                      <option key={m.membershipId} value={m.membershipId}>
                        {m.displayName}
                      </option>
                    ))}
                </select>
              </Label>
            ))}
          </div>
          <div className="grid grid-cols-3 gap-3">
            {(
              [
                ["target", "weekBoard.target", 1, 100],
                ["points", "weekBoard.points", 0, 10],
              ] as const
            ).map(([field, label, min, max]) => (
              <Label key={field}>
                {t(label)}
                <Input
                  className="mt-1"
                  type="number"
                  required
                  min={min}
                  max={max}
                  value={goal[field]}
                  onChange={(e) => update(i, { [field]: e.target.valueAsNumber || 0 })}
                />
              </Label>
            ))}
            <Label>
              {t("weekBoard.due")}
              <select className={`${selectClass} mt-1`} value={goal.dueDay} onChange={(e) => update(i, { dueDay: Number(e.target.value) })}>
                {Array.from({ length: 7 }, (_, day) => (
                  <option key={day} value={day}>
                    {weekdayName((day + 6) % 7, locale)}
                  </option>
                ))}
              </select>
            </Label>
          </div>
        </fieldset>
      ))}
      {save.isError && (
        <p role="alert" className="text-sm text-missed">
          {errorText(save.error)}{" "}
          <button type="button" onClick={reload} className="underline">
            {t("weekBoard.reloadTemplate")}
          </button>
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={save.isPending || goals.length >= 30}
          onClick={() => setGoals((all) => [...all, { ...emptyGoal }])}
        >
          <Plus />
          {t("weekBoard.addGoal")}
        </Button>
        <Button type="submit" loading={save.isPending} disabled={members.length < 2 && goals.length > 0}>
          {t("common.save")}
        </Button>
      </div>
      {members.length < 2 && <p className="text-sm text-muted-foreground">{t("weekBoard.twoMembers")}</p>}
    </form>
  );
}
