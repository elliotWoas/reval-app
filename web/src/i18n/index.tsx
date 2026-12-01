import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { fa } from "./fa";
import { en } from "./en";
import { store } from "@/lib/utils";
import type { Locale } from "@/lib/dates";
import { ApiError } from "@/api/client";

export type Key = keyof typeof fa;
type Vars = Record<string, string | number>;

const dictionaries: Record<Locale, Record<Key, string>> = { fa, en };
const RTL: Record<Locale, boolean> = { fa: true, en: false };
export const LOCALES: Locale[] = ["fa", "en"];

interface I18n {
  locale: Locale;
  dir: "rtl" | "ltr";
  setLocale: (l: Locale) => void;
  t: (key: Key, vars?: Vars) => string;
  num: (n: number) => string;
  pct: (rate: number) => string;
  errorText: (e: unknown) => string;
}

const Ctx = createContext<I18n | null>(null);

function initialLocale(): Locale {
  const saved = store.get("locale");
  return saved === "en" || saved === "fa" ? saved : "fa";
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(initialLocale);
  const dir = RTL[locale] ? "rtl" : "ltr";

  useEffect(() => {
    document.documentElement.lang = locale;
    document.documentElement.dir = dir;
  }, [locale, dir]);

  const setLocale = useCallback((l: Locale) => {
    store.set("locale", l);
    setLocaleState(l);
  }, []);

  const value = useMemo<I18n>(() => {
    const nf = new Intl.NumberFormat(locale === "fa" ? "fa-IR" : "en-US");
    const num = (n: number) => nf.format(n);
    const t = (key: Key, vars?: Vars) => {
      let s: string = dictionaries[locale][key] ?? key;
      if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll(`{${k}}`, typeof v === "number" ? num(v) : v);
      return s;
    };
    const pct = (rate: number) => t("common.percent", { n: Math.round(rate * 100) });
    const errorText = (e: unknown) => {
      const code = e instanceof ApiError ? e.code : "unknown";
      const key = `error.${code}` as Key;
      return key in fa ? t(key) : t("error.unknown");
    };
    return { locale, dir, setLocale, t, num, pct, errorText };
  }, [locale, dir, setLocale]);

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useI18n() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useI18n outside I18nProvider");
  return v;
}
