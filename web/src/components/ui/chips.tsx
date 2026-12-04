import { cn } from "@/lib/utils";

export interface Chip<T> {
  value: T;
  label: string;
}

/** Single choice among a few short options, drawn as pills that wrap. */
export function Chips<T extends string | number>({
  value,
  onChange,
  options,
  label,
  disabled,
  className,
}: {
  value: T;
  onChange: (v: T) => void;
  options: Chip<T>[];
  label: string;
  disabled?: boolean;
  className?: string;
}) {
  return (
    <div role="radiogroup" aria-label={label} className={cn("flex flex-wrap gap-2", className)}>
      {options.map((o) => (
        <button
          key={String(o.value)}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          disabled={disabled}
          onClick={() => onChange(o.value)}
          className={cn(
            "h-9 min-w-9 rounded-full border px-3.5 text-[13px] tabular transition-colors disabled:opacity-50",
            value === o.value ? "border-accent bg-accent-soft font-medium text-accent" : "bg-surface",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

/** Options from a list of values, keeping the current value even when it is not one of them. */
export function withCurrent<T>(values: T[], current: T): T[] {
  return values.includes(current) ? values : [...values, current].sort((a, b) => Number(a) - Number(b));
}
