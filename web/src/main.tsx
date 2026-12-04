import { Component, StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import "./styles/index.css";
import { App } from "./app/app";
import { sdkLoaded } from "./lib/telegram";

if (!sdkLoaded) console.warn("Telegram SDK not loaded");

/** Shows a crash on screen instead of a blank page, so it can be reported. */
function showFatal(message: string) {
  const root = document.getElementById("root");
  if (!root || root.dataset.fatal) return;
  root.dataset.fatal = "1";
  root.innerHTML = "";
  const box = document.createElement("div");
  box.style.cssText = "padding:24px;font:14px/1.7 system-ui,sans-serif;direction:ltr;text-align:left;word-break:break-word";
  const title = document.createElement("p");
  title.style.cssText = "font-weight:600;margin:0 0 8px";
  title.textContent = "The app failed to start / برنامه اجرا نشد";
  const detail = document.createElement("pre");
  detail.style.cssText = "white-space:pre-wrap;font-size:12px;opacity:.75;margin:0";
  detail.textContent = `${message}\n\n${navigator.userAgent}`;
  box.append(title, detail);
  root.append(box);
}

window.addEventListener("error", (e) => showFatal(String(e.error?.stack ?? e.message)));
window.addEventListener("unhandledrejection", (e) => {
  if (!document.getElementById("root")?.childElementCount) showFatal(String(e.reason?.stack ?? e.reason));
});

class Boundary extends Component<{ children: ReactNode }, { error: Error | null }> {
  state = { error: null as Error | null };
  static getDerivedStateFromError(error: Error) {
    return { error };
  }
  componentDidCatch(error: Error) {
    showFatal(String(error.stack ?? error.message));
  }
  render() {
    return this.state.error ? null : this.props.children;
  }
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Boundary>
      <App />
    </Boundary>
  </StrictMode>,
);
