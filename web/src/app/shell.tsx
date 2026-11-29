import { NavLink, Outlet, ScrollRestoration } from "react-router";
import { BarChart3, CalendarDays, LayoutGrid, SunMedium, Users } from "lucide-react";
import { useI18n, type Key } from "@/i18n";
import { cn } from "@/lib/utils";
import { TelegramBackButton } from "./navigation";

const TABS: { to: string; label: Key; icon: typeof SunMedium }[] = [
  { to: "/", label: "nav.today", icon: SunMedium },
  { to: "/board", label: "nav.board", icon: LayoutGrid },
  { to: "/history", label: "nav.history", icon: CalendarDays },
  { to: "/reports", label: "nav.reports", icon: BarChart3 },
  { to: "/team", label: "nav.team", icon: Users },
];

export function Shell() {
  const { t } = useI18n();
  return (
    <div className="min-h-dvh">
      <TelegramBackButton />
      <ScrollRestoration />
      <main className="pt-safe mx-auto w-full max-w-lg px-4 pb-[calc(84px+env(safe-area-inset-bottom))]">
        <Outlet />
      </main>
      <nav
        aria-label={t("app.name")}
        className="pb-safe fixed inset-x-0 bottom-0 z-30 border-t bg-[color-mix(in_oklab,var(--surface)_88%,transparent)] backdrop-blur-md"
      >
        <ul className="mx-auto grid max-w-lg grid-cols-5">
          {TABS.map(({ to, label, icon: Icon }) => (
            <li key={to}>
              <NavLink
                to={to}
                end={to === "/"}
                className={({ isActive }) =>
                  cn(
                    "flex h-15 flex-col items-center justify-center gap-0.5 text-[11px] font-medium transition-colors",
                    isActive ? "text-accent" : "text-faint hover:text-muted-foreground",
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    <Icon className="size-[22px]" strokeWidth={isActive ? 2.2 : 1.8} aria-hidden />
                    {t(label)}
                  </>
                )}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
    </div>
  );
}
