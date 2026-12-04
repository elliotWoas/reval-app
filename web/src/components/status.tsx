import { Check, X } from "lucide-react";
import type { Final, Task } from "@/api/types";
import { cn } from "@/lib/utils";

/** Task outcome as a mark: filled check, half disc, cross, or an empty ring with progress. */
export function StatusMark({
  task,
  size = 24,
  className,
}: {
  task: Pick<Task, "effectiveFinal" | "progress">;
  size?: number;
  className?: string;
}) {
  const f = task.effectiveFinal;
  const box = { width: size, height: size };
  if (f === "done")
    return (
      <span style={box} className={cn("grid shrink-0 place-items-center rounded-full bg-done text-white", className)}>
        <Check className="size-[62%]" strokeWidth={3} />
      </span>
    );
  if (f === "not_done")
    return (
      <span style={box} className={cn("grid shrink-0 place-items-center rounded-full bg-missed-soft text-missed", className)}>
        <X className="size-[58%]" strokeWidth={2.75} />
      </span>
    );
  if (f === "partial")
    return (
      <span
        style={box}
        className={cn("relative grid shrink-0 place-items-center overflow-hidden rounded-full border-2 border-partial", className)}
      >
        <span className="absolute inset-y-0 end-0 w-1/2 bg-partial" />
      </span>
    );
  // open: ring that fills with check-in progress
  const p = Math.max(0, Math.min(100, task.progress ?? 0));
  const r = size / 2 - 1.5;
  const c = 2 * Math.PI * r;
  return (
    <svg style={box} viewBox={`0 0 ${size} ${size}`} className={cn("shrink-0 -rotate-90", className)} aria-hidden>
      <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--input)" strokeWidth="2" />
      {p > 0 && (
        <circle
          cx={size / 2}
          cy={size / 2}
          r={r}
          fill="none"
          stroke="var(--accent)"
          strokeWidth="2.5"
          strokeDasharray={`${(p / 100) * c} ${c}`}
          strokeLinecap="round"
        />
      )}
    </svg>
  );
}

export const finalTone: Record<Final, string> = {
  done: "text-done bg-done-soft",
  partial: "text-partial bg-partial-soft",
  not_done: "text-missed bg-missed-soft",
};

export function Pill({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <span className={cn("inline-flex h-6 items-center gap-1 rounded-full px-2.5 text-[12px] font-medium", className)}>{children}</span>
  );
}
