import { NavLink } from "react-router";
import { useI18n } from "@/i18n";
import { cn } from "@/lib/utils";

export function BoardTabs() {
  const { t } = useI18n();
  return (
    <nav aria-label={t("board.title")} className="mb-4 grid grid-cols-2 gap-1 rounded-xl bg-surface-2 p-1">
      {(
        [
          ["/board", "board.title"],
          ["/board/week", "weekBoard.title"],
        ] as const
      ).map(([to, label]) => (
        <NavLink
          key={to}
          to={to}
          end
          className={({ isActive }) =>
            cn(
              "rounded-lg px-2 py-2 text-center text-sm font-medium",
              isActive ? "bg-surface text-foreground shadow-sm" : "text-muted-foreground",
            )
          }
        >
          {t(label)}
        </NavLink>
      ))}
    </nav>
  );
}
