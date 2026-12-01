import * as Dialog from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import type { ReactNode } from "react";
import { useBackHandler } from "@/app/navigation";
import { useI18n } from "@/i18n";
import { cn } from "@/lib/utils";

interface SheetProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  children: ReactNode;
  footer?: ReactNode;
  className?: string;
}

/** Bottom sheet: the app's only overlay pattern. Telegram's Back button closes it. */
export function Sheet({ open, onOpenChange, title, description, children, footer, className }: SheetProps) {
  const { t } = useI18n();
  useBackHandler(open, () => onOpenChange(false));
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-[var(--overlay)] animate-[fade-in_160ms_ease-out]" />
        <Dialog.Content
          className={cn(
            "fixed inset-x-0 bottom-0 z-50 mx-auto flex max-h-[88dvh] w-full max-w-lg flex-col rounded-t-[22px] border-t bg-surface shadow-float outline-none animate-[sheet-in_220ms_cubic-bezier(.2,.8,.2,1)]",
            className,
          )}
          aria-describedby={description ? undefined : undefined}
        >
          <div className="mx-auto mt-2 h-1 w-9 rounded-full bg-border" aria-hidden />
          <div className="flex items-start gap-3 px-5 pt-3 pb-2">
            <div className="min-w-0 flex-1">
              <Dialog.Title className="text-[17px] font-semibold leading-7">{title}</Dialog.Title>
              {description ? (
                <Dialog.Description className="text-[13px] leading-5 text-muted-foreground">{description}</Dialog.Description>
              ) : (
                <Dialog.Description className="sr-only">{title}</Dialog.Description>
              )}
            </div>
            <Dialog.Close
              className="-me-2 grid size-9 place-items-center rounded-full text-muted-foreground hover:bg-surface-2"
              aria-label={t("common.close")}
            >
              <X className="size-[18px]" />
            </Dialog.Close>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto px-5 pb-4">{children}</div>
          {footer ? (
            <div className="border-t px-5 pt-3 pb-[max(env(safe-area-inset-bottom),12px)]">{footer}</div>
          ) : (
            <div className="pb-safe" />
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
