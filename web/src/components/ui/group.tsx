import type { ComponentProps, ReactNode } from "react";
import { cn } from "@/lib/utils";

/** A titled section. The app groups content in inset lists rather than floating cards. */
export function Section({
  title,
  action,
  children,
  className,
  hint,
}: {
  title?: string;
  action?: ReactNode;
  hint?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("mt-6", className)}>
      {(title || action) && (
        <div className="mb-2 flex min-h-7 items-center justify-between gap-3 px-1">
          {title ? <h2 className="text-[13px] font-semibold text-muted-foreground">{title}</h2> : <span />}
          {action}
        </div>
      )}
      {children}
      {hint ? <p className="mt-2 px-1 text-[12px] leading-5 text-faint">{hint}</p> : null}
    </section>
  );
}

export function Group({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("overflow-hidden rounded-2xl border bg-surface", className)} {...props} />;
}

export function Row({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("flex min-h-13 items-center gap-3 px-4 py-3 [&:not(:last-child)]:border-b", className)} {...props} />;
}
