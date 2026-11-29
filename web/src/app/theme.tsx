import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { onThemeChange, paintChrome, telegramColorScheme } from "@/lib/telegram";
import { store } from "@/lib/utils";

export type ThemePref = "system" | "light" | "dark";

/** Background colors, kept in sync with --background in styles/index.css (Telegram needs hex). */
const CHROME = { light: "#f5f7f6", dark: "#0e1312" };

interface ThemeCtx {
  pref: ThemePref;
  resolved: "light" | "dark";
  setPref: (p: ThemePref) => void;
}
const Ctx = createContext<ThemeCtx | null>(null);

function systemScheme(): "light" | "dark" {
  // inside Telegram, "system" follows the Telegram client's theme
  const tg = telegramColorScheme();
  if (tg) return tg;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [pref, setPrefState] = useState<ThemePref>(() => {
    const p = store.get("theme");
    return p === "light" || p === "dark" ? p : "system";
  });
  const [system, setSystem] = useState(systemScheme);

  useEffect(() => {
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
    const update = () => setSystem(systemScheme());
    mq?.addEventListener("change", update);
    const off = onThemeChange(update);
    return () => {
      mq?.removeEventListener("change", update);
      off();
    };
  }, []);

  const resolved = pref === "system" ? system : pref;

  useEffect(() => {
    document.documentElement.classList.toggle("dark", resolved === "dark");
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", CHROME[resolved]);
    paintChrome(CHROME[resolved]);
  }, [resolved]);

  const setPref = (p: ThemePref) => {
    store.set("theme", p);
    setPrefState(p);
  };

  return <Ctx.Provider value={{ pref, resolved, setPref }}>{children}</Ctx.Provider>;
}

export function useTheme() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useTheme outside ThemeProvider");
  return v;
}
