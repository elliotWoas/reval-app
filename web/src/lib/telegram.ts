/**
 * The only module that talks to the Telegram WebApp SDK. Everything else uses these functions,
 * so the app keeps working in an ordinary browser (development, or a future web deployment).
 */
// Importing the package runs Telegram's official telegram-web-app.js, which creates
// window.Telegram.WebApp. The package is CommonJS: its default export is not the WebApp object once
// bundled, and a bare side-effect import gets tree-shaken away. So keep a live reference to the
// import (which keeps the script in the bundle) and always read the global.
import sdk from "@twa-dev/sdk";

type TG = typeof sdk;

/** Referenced so the bundler keeps the SDK module. */
export const sdkLoaded = sdk !== undefined;

function tg(): TG | null {
  try {
    const w = (window as unknown as { Telegram?: { WebApp?: TG } }).Telegram?.WebApp;
    return w && typeof w.initData === "string" && w.initData !== "" ? w : null;
  } catch {
    return null;
  }
}

/** True when running inside a Telegram client with signed init data. */
export const inTelegram = (): boolean => tg() !== null;

/** Raw, signed init data. The server verifies it; the client never trusts its contents. */
export const initData = (): string => tg()?.initData ?? "";

/** Telegram's light/dark preference, or null outside Telegram. */
export const telegramColorScheme = (): "light" | "dark" | null => tg()?.colorScheme ?? null;

export const telegramLanguage = (): string | undefined => tg()?.initDataUnsafe?.user?.language_code;

export function startParam(): string | undefined {
  return tg()?.initDataUnsafe?.start_param;
}

function supports(version: string): boolean {
  const t = tg();
  return !!t && t.isVersionAtLeast(version);
}

/** Tell Telegram the app is ready and take the full height. */
export function ready() {
  const t = tg();
  if (!t) return;
  t.ready();
  t.expand();
  if (supports("7.7")) t.disableVerticalSwipes();
}

export function onThemeChange(cb: () => void): () => void {
  const t = tg();
  if (!t) return () => {};
  t.onEvent("themeChanged", cb);
  return () => t.offEvent("themeChanged", cb);
}

/** Match Telegram's header and background to the app surface. */
export function paintChrome(background: string) {
  const t = tg();
  if (!t || !supports("6.1")) return;
  t.setHeaderColor(background as `#${string}`);
  t.setBackgroundColor(background as `#${string}`);
  if (supports("7.10")) t.setBottomBarColor(background as `#${string}`);
}

// ---- back button

export function showBackButton(onClick: () => void): () => void {
  const t = tg();
  if (!t || !supports("6.1")) return () => {};
  t.BackButton.onClick(onClick);
  t.BackButton.show();
  return () => {
    t.BackButton.offClick(onClick);
    t.BackButton.hide();
  };
}

// ---- main button

export interface MainButtonState {
  text: string;
  onClick: () => void;
  disabled?: boolean;
  loading?: boolean;
}

/** Shows Telegram's main button. Returns a cleanup that hides it. */
export function setMainButton(s: MainButtonState): () => void {
  const t = tg();
  if (!t) return () => {};
  const mb = t.MainButton;
  mb.setText(s.text);
  if (s.disabled) mb.disable();
  else mb.enable();
  if (s.loading) mb.showProgress(false);
  else mb.hideProgress();
  mb.onClick(s.onClick);
  mb.show();
  return () => {
    mb.offClick(s.onClick);
    mb.hideProgress();
    mb.hide();
  };
}

// ---- feedback and links

export function haptic(kind: "success" | "error" | "warning" | "light" | "select") {
  const t = tg();
  if (!t || !supports("6.1")) return;
  if (kind === "light") t.HapticFeedback.impactOccurred("light");
  else if (kind === "select") t.HapticFeedback.selectionChanged();
  else t.HapticFeedback.notificationOccurred(kind);
}

/** Open a t.me link inside Telegram, or a new tab elsewhere. */
export function openTelegramLink(url: string) {
  const t = tg();
  if (t) t.openTelegramLink(url);
  else window.open(url, "_blank", "noopener");
}

export function close() {
  tg()?.close();
}
