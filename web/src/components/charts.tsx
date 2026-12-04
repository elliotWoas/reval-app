import type { Counts } from "@/api/types";
import { cn } from "@/lib/utils";

/** Ring for a 0..1 rate. The number in the middle is the figure itself, never a made-up score. */
export function ProgressRing({
  rate,
  size = 88,
  stroke = 8,
  children,
}: {
  rate: number;
  size?: number;
  stroke?: number;
  children?: React.ReactNode;
}) {
  const r = (size - stroke) / 2;
  const c = 2 * Math.PI * r;
  const v = Math.max(0, Math.min(1, rate));
  return (
    <div className="relative shrink-0" style={{ width: size, height: size }}>
      <svg width={size} height={size} className="-rotate-90" aria-hidden>
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke="var(--surface-2)" strokeWidth={stroke} />
        {v > 0 && (
          <circle
            cx={size / 2}
            cy={size / 2}
            r={r}
            fill="none"
            stroke="var(--accent)"
            strokeWidth={stroke}
            strokeLinecap="round"
            strokeDasharray={`${v * c} ${c}`}
            className="transition-[stroke-dasharray] duration-500"
          />
        )}
      </svg>
      <div className="absolute inset-0 grid place-items-center text-center">{children}</div>
    </div>
  );
}

/** Horizontal stacked bar of task outcomes. */
export function OutcomeBar({ counts, className }: { counts: Counts; className?: string }) {
  const total = Math.max(counts.total, 1);
  const seg = [
    { n: counts.done, c: "bg-done" },
    { n: counts.partial, c: "bg-partial" },
    { n: counts.notDone, c: "bg-missed" },
    { n: counts.unknown, c: "bg-input" },
  ];
  return (
    <div className={cn("flex h-2 gap-0.5 overflow-hidden rounded-full bg-surface-2", className)} aria-hidden>
      {seg.map((s, i) => (s.n > 0 ? <div key={i} className={s.c} style={{ width: `${(s.n / total) * 100}%` }} /> : null))}
    </div>
  );
}

export interface BarDatum {
  key: string;
  label: string;
  counts: Counts | null; // null: not a work day / not counted
  marker?: string; // small text under the label (e.g. leave)
  highlight?: boolean;
}

/** Column chart of tasks per day, stacked by outcome. Height is the number of tasks. */
export function DayBars({ data, ariaLabel }: { data: BarDatum[]; ariaLabel: string }) {
  const max = Math.max(1, ...data.map((d) => d.counts?.total ?? 0));
  return (
    <div role="img" aria-label={ariaLabel} className="flex h-40 items-end gap-2">
      {data.map((d) => {
        const c = d.counts;
        const h = c ? (c.total / max) * 100 : 0;
        return (
          <div key={d.key} className="flex h-full min-w-0 flex-1 flex-col items-center gap-1.5">
            <div className="flex w-full flex-1 items-end justify-center">
              {c && c.total > 0 ? (
                <div className="flex w-full max-w-7 flex-col-reverse overflow-hidden rounded-md" style={{ height: `${h}%` }}>
                  <div className="bg-done" style={{ flex: c.done }} />
                  <div className="bg-partial" style={{ flex: c.partial }} />
                  <div className="bg-missed" style={{ flex: c.notDone }} />
                  <div className="bg-input" style={{ flex: c.unknown }} />
                </div>
              ) : (
                <div className={cn("h-1 w-full max-w-7 rounded-full", c ? "bg-surface-2" : "bg-transparent")} />
              )}
            </div>
            <span className={cn("text-[11px] leading-4", d.highlight ? "font-semibold text-foreground" : "text-faint")}>{d.label}</span>
            <span className="h-3 text-[10px] leading-3 text-faint">{d.marker ?? ""}</span>
          </div>
        );
      })}
    </div>
  );
}

export function Legend({ items }: { items: { label: string; className: string }[] }) {
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1">
      {items.map((i) => (
        <span key={i.label} className="inline-flex items-center gap-1.5 text-[12px] text-muted-foreground">
          <span className={cn("size-2 rounded-full", i.className)} />
          {i.label}
        </span>
      ))}
    </div>
  );
}
