export function Thinking() {
  return (
    <span aria-hidden="true" className="flex h-6 items-center gap-1">
      <span className="size-2 animate-thinking rounded-pill bg-ink-muted" />
      <span className="size-2 animate-thinking rounded-pill bg-ink-muted delay-second" />
      <span className="size-2 animate-thinking rounded-pill bg-ink-muted delay-third" />
    </span>
  );
}
