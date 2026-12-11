import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";
import { ChevronLeft, ChevronRight, Palmtree, Send, Star } from "lucide-react";
import { useBoardPoints, useRename } from "@/api/hooks";
import { useTheme, type ThemePref } from "@/app/theme";
import { useTeam } from "@/app/team";
import { PageHeader } from "@/components/page";
import { ErrorState } from "@/components/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/field";
import { Group, Row, Section } from "@/components/ui/group";
import { Segmented } from "@/components/ui/segmented";
import { Sheet } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { LOCALES, useI18n } from "@/i18n";
import { clockLabel, dayLabel, weekdayName, type Locale } from "@/lib/dates";
import { openTelegramLink } from "@/lib/telegram";

export function ProfilePage() {
  const { t, locale, setLocale } = useI18n();
  const { me, team } = useTeam();
  const { pref, setPref } = useTheme();
  const [rename, setRename] = useState(false);
  const Chevron = locale === "fa" ? ChevronLeft : ChevronRight;
  const s = team.schedule;
  // list work days in team-week order, Saturday first
  const days = [6, 0, 1, 2, 3, 4, 5].filter((d) => s.workDays.includes(d)).map((d) => weekdayName(d, locale));
  const fullName = [me.user.firstName, me.user.lastName].filter(Boolean).join(" ");

  return (
    <>
      <PageHeader title={t("me.title")} back />
      <Group className="flex items-center gap-4 px-4 py-4">
        {me.user.photoUrl ? (
          <img src={me.user.photoUrl} alt="" className="size-14 rounded-full object-cover" referrerPolicy="no-referrer" />
        ) : (
          <span className="grid size-14 place-items-center rounded-full bg-accent-soft text-[22px] font-bold text-accent">
            {(team.displayName || fullName).slice(0, 1)}
          </span>
        )}
        <div className="min-w-0 flex-1">
          <p className="truncate text-[17px] font-semibold">{team.displayName}</p>
          <p className="truncate text-[13px] text-muted-foreground">
            {fullName}
            {me.user.username ? <span dir="ltr"> @{me.user.username}</span> : null}
          </p>
        </div>
        <Button size="sm" variant="secondary" onClick={() => setRename(true)}>
          {t("me.rename")}
        </Button>
      </Group>

      <div id="points" className="scroll-mt-4">
        <ProfilePoints teamId={team.id} />
      </div>

      <Section>
        <Group>
          <Link to="/me/leaves" className="flex min-h-13 items-center gap-3 px-4 py-3 hover:bg-surface-2">
            <Palmtree className="size-5 text-accent" />
            <span className="flex-1 text-[15px]">{t("me.leaves")}</span>
            <Chevron className="size-4 text-faint" />
          </Link>
        </Group>
      </Section>

      <Section title={t("me.appearance")}>
        <Segmented<ThemePref>
          label={t("me.appearance")}
          value={pref}
          onChange={setPref}
          options={[
            { value: "system", label: t("me.theme.system") },
            { value: "light", label: t("me.theme.light") },
            { value: "dark", label: t("me.theme.dark") },
          ]}
        />
      </Section>

      <Section title={t("me.language")}>
        <Segmented<Locale>
          label={t("me.language")}
          value={locale}
          onChange={setLocale}
          options={LOCALES.map((l) => ({ value: l, label: l === "fa" ? "فارسی" : "English" }))}
        />
      </Section>

      <Section title={t("me.schedule")} hint={t("me.scheduleHint")}>
        <Group>
          <Row>
            <span className="shrink-0 text-[14px] text-muted-foreground">{t("me.workDays")}</span>
            <span className="flex-1 text-end text-[14px]">{days.join(t("common.sep"))}</span>
          </Row>
          {(
            [
              ["rail.morning", s.morning],
              ["rail.deadline", s.deadline],
              ["rail.evening", s.evening],
              ["rail.summary", s.summary],
            ] as const
          ).map(([k, v]) => (
            <Row key={k}>
              <span className="flex-1 text-[14px] text-muted-foreground">{t(k)}</span>
              <span className="text-[14px] tabular">{clockLabel(v, locale)}</span>
            </Row>
          ))}
          {s.checkins.length > 0 && (
            <Row>
              <span className="flex-1 text-[14px] text-muted-foreground">{t("me.checkins")}</span>
              <span className="text-[14px] tabular">{s.checkins.map((c) => clockLabel(c, locale)).join(t("common.sep"))}</span>
            </Row>
          )}
        </Group>
      </Section>

      <Section title={t("me.notifications")} hint={t("me.notificationsHint")}>
        {me.botUsername ? (
          <Button variant="outline" className="w-full" onClick={() => openTelegramLink(`https://t.me/${me.botUsername}`)}>
            <Send />
            {t("me.openBot")}
          </Button>
        ) : null}
      </Section>

      <Section title={t("me.about")}>
        <p className="px-1 text-[13px] leading-6 text-muted-foreground">{t("me.aboutBody")}</p>
      </Section>

      <RenameSheet open={rename} onOpenChange={setRename} />
    </>
  );
}

function ProfilePoints({ teamId }: { teamId: string }) {
  const { t, locale, num } = useI18n();
  const q = useBoardPoints(teamId);
  const points = q.data;
  return (
    <Section title={t("me.pointsTitle")}>
      {points ? (
        <Group>
          <Row className="min-h-18 bg-partial-soft">
            <Star className="size-5 shrink-0 fill-current text-partial" aria-hidden />
            <div className="min-w-0 flex-1">
              <p className="text-[15px] font-semibold">{t("me.pointsTotal")}</p>
              <p className="text-[12px] text-muted-foreground">
                {t("me.pointsBreakdown", { board: points.boardTotal, weekly: points.weekBoardTotal })}
              </p>
            </div>
            <span className="text-[24px] font-bold text-partial tabular">{num(points.total)}</span>
          </Row>
          <Row>
            <Star className="size-5 shrink-0 text-accent" aria-hidden />
            <div className="flex-1">
              <p className="text-[15px] font-medium">{t("me.pointsCurrent")}</p>
              <p className="text-[13px] text-muted-foreground">
                {t("me.pointsDates", { from: dayLabel(points.start, locale), to: dayLabel(points.end, locale) })}
              </p>
            </div>
            <span className="text-[22px] font-bold tabular">{num(points.current)}</span>
          </Row>
          <Row>
            <span className="flex-1 text-[14px] text-muted-foreground">{t("me.pointsPrevious")}</span>
            <span className="text-[15px] font-semibold tabular">{num(points.previous)}</span>
          </Row>
        </Group>
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : (
        <div role="status" aria-label={t("common.loading")}>
          <Skeleton className="h-28" />
        </div>
      )}
    </Section>
  );
}

function RenameSheet({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t, errorText } = useI18n();
  const { me, team } = useTeam();
  const [name, setName] = useState(team.displayName);
  const m = useRename(team.id);
  const valid = name.trim().length > 0 && name.trim().length <= me.limits.displayNameMax;
  return (
    <Sheet
      open={open}
      onOpenChange={(o) => {
        if (o) setName(team.displayName);
        onOpenChange(o);
      }}
      title={t("me.rename")}
      description={t("me.displayName")}
      footer={
        <Button
          className="w-full"
          size="lg"
          disabled={!valid}
          loading={m.isPending}
          onClick={() =>
            m.mutate(name.trim(), {
              onSuccess: () => {
                toast.success(t("me.renamed"));
                onOpenChange(false);
              },
              onError: (e) => toast.error(errorText(e)),
            })
          }
        >
          {t("common.save")}
        </Button>
      }
    >
      <Input
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={me.limits.displayNameMax}
        aria-label={t("me.displayName")}
        autoFocus
      />
    </Sheet>
  );
}
