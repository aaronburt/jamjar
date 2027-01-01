import { useId, type ReactNode } from "react";

interface SectionProps {
  title: string;
  children: ReactNode;
}

export function Section({ title, children }: SectionProps) {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className="flex flex-col gap-5 border-t-2 border-hairline pt-8"
    >
      <h2 id={id} className="font-display text-title-sm">
        {title}
      </h2>
      {children}
    </section>
  );
}
