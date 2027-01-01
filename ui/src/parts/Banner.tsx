import { WarningCircleIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";

interface BannerProps {
  headline: ReactNode;
  children: ReactNode;
}

export function Banner({ headline, children }: BannerProps) {
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-md border-2 border-danger bg-danger-tint px-5 py-4 text-ui text-ink"
    >
      <span className="mt-1 text-danger">
        <WarningCircleIcon
          weight="bold"
          className="size-5 flex-none"
          aria-hidden="true"
        />
      </span>
      <p className="min-w-0 flex-1">
        <strong className="font-bold">{headline}</strong> {children}
      </p>
    </div>
  );
}
