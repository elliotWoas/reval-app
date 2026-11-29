import { useEffect, useRef, useSyncExternalStore } from "react";
import { useLocation, useNavigate } from "react-router";
import { inTelegram, setMainButton, showBackButton } from "@/lib/telegram";

/**
 * Back handling. Open overlays (sheets, dialogs) push a handler; Telegram's Back button closes
 * the top overlay first, then goes back in the router. Outside Telegram overlays close normally.
 */
const stack: Array<() => void> = [];
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());

export function useBackHandler(active: boolean, onBack: () => void) {
  const ref = useRef(onBack);
  ref.current = onBack;
  useEffect(() => {
    if (!active) return;
    const fn = () => ref.current();
    stack.push(fn);
    emit();
    return () => {
      const i = stack.lastIndexOf(fn);
      if (i >= 0) stack.splice(i, 1);
      emit();
    };
  }, [active]);
}

const ROOTS = new Set(["/", "/board", "/history", "/reports", "/team"]);

/** Mount once inside the router: drives Telegram's Back button. */
export function TelegramBackButton() {
  const loc = useLocation();
  const nav = useNavigate();
  const depth = useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => stack.length,
  );
  const visible = depth > 0 || !ROOTS.has(loc.pathname);
  useEffect(() => {
    if (!visible) return;
    return showBackButton(() => {
      const top = stack[stack.length - 1];
      if (top) top();
      else nav(-1);
    });
  }, [visible, nav]);
  return null;
}

/**
 * The primary action of a sheet. Inside Telegram it becomes the native Main Button and the
 * function returns true, so the caller hides its own button; otherwise the caller renders one.
 */
export function usePrimaryAction(
  active: boolean,
  opts: { text: string; onClick: () => void; disabled?: boolean; loading?: boolean },
): boolean {
  const native = inTelegram();
  const ref = useRef(opts.onClick);
  ref.current = opts.onClick;
  useEffect(() => {
    if (!native || !active) return;
    return setMainButton({ text: opts.text, onClick: () => ref.current(), disabled: opts.disabled, loading: opts.loading });
  }, [native, active, opts.text, opts.disabled, opts.loading]);
  return native;
}
