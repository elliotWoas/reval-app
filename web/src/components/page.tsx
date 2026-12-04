import { useState, type ReactNode } from "react";
import { ArrowLeft, ArrowRight, Check, ChevronDown } from "lucide-react";
import { Link, useLocation, useNavigate } from "react-router";
import { inTelegram } from "@/lib/telegram";
import { Button } from "@/components/ui/button";
import { useTeam } from "@/app/team";
import { Sheet } from "@/components/ui/sheet";
import { useI18n } from "@/i18n";
import { cn } from "@/lib/utils";

/** Screen title with the current team; with several teams the team name switches teams. */
export function PageHeader({ title, subtitle, action, back }: { title: string; subtitle?: string; action?: ReactNode; back?: boolean }) {
  const { t, dir } = useI18n();
  const nav = useNavigate();
  // inside Telegram the native Back button does this
  const showBack = back && !inTelegram();
  const BackIcon = dir === "rtl" ? ArrowRight : ArrowLeft;
  const { me, team, setTeam } = useTeam();
  const [open, setOpen] = useState(false);
  const multi = me.teams.length > 1;
  return (
    <header className="mb-5 flex items-end gap-3 pt-2">
      {showBack && (
        <Button size="icon" variant="ghost" className="-ms-2 mb-1" onClick={() => nav(-1)} aria-label={t("common.back")}>
          <BackIcon />
        </Button>
      )}
      <div className="min-w-0 flex-1">
        {multi ? (
          <button
            type="button"
            onClick={() => setOpen(true)}
            className="mb-1 inline-flex max-w-full items-center gap-1 rounded-full bg-surface-2 py-0.5 ps-2.5 pe-2 text-[12px] font-medium text-muted-foreground"
          >
            <span className="truncate">{team.name}</span>
            <ChevronDown className="size-3.5 shrink-0" />
          </button>
        ) : (
          <p className="mb-0.5 truncate text-[12px] font-medium text-faint">{team.name}</p>
        )}
        <h1 className="text-[24px] font-bold leading-9 tracking-[-0.01em]">{title}</h1>
        {subtitle ? <p className="text-[14px] text-muted-foreground">{subtitle}</p> : null}
      </div>
      {action}
      <ProfileButton />
      {multi && (
        <Sheet open={open} onOpenChange={setOpen} title={t("me.teams")}>
          <div className="-mx-1">
            {me.teams.map((x) => (
              <button
                key={x.id}
                type="button"
                onClick={() => {
                  setTeam(x.id);
                  setOpen(false);
                }}
                className={cn(
                  "flex w-full items-center gap-3 rounded-xl px-3 py-3 text-start hover:bg-surface-2",
                  x.id === team.id && "bg-accent-soft",
                )}
              >
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[15px] font-medium">{x.name}</span>
                  <span className="text-[12px] text-muted-foreground">{x.isOwner ? t("me.owner") : t("me.member")}</span>
                </span>
                {x.id === team.id && <Check className="size-5 text-accent" />}
              </button>
            ))}
          </div>
        </Sheet>
      )}
    </header>
  );
}

/** The user's avatar; opens the profile screen (it is not a tab). */
function ProfileButton() {
  const { t } = useI18n();
  const { me, team } = useTeam();
  const loc = useLocation();
  if (loc.pathname.startsWith("/me")) return null;
  const initial = (team.displayName || me.user.firstName).slice(0, 1);
  return (
    <Link
      to="/me"
      aria-label={t("nav.profile")}
      className="mb-1 grid size-10 shrink-0 place-items-center overflow-hidden rounded-full bg-accent-soft text-[15px] font-bold text-accent"
    >
      {me.user.photoUrl ? <img src={me.user.photoUrl} alt="" className="size-full object-cover" referrerPolicy="no-referrer" /> : initial}
    </Link>
  );
}
