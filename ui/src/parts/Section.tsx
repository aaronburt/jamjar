import { useId, type ReactNode } from "react";

interface SectionProps {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}

export function Section({ title, action, children }: SectionProps) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2">
      <div className="flex min-h-control items-center justify-between gap-3">
        <h2 id={id} className="text-ui font-bold text-ink-muted">
          {title}
        </h2>
        {action}
      </div>
      {children}
    </section>
  );
}
