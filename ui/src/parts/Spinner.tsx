export function Spinner() {
  return (
    <svg
      className="size-5 flex-none animate-spin"
      viewBox="0 0 20 20"
      aria-hidden="true"
    >
      <circle
        cx="10"
        cy="10"
        r="8"
        fill="none"
        className="stroke-current"
        strokeOpacity="0.3"
        strokeWidth="2.5"
      />
      <path
        d="M10 2 A8 8 0 0 1 18 10"
        fill="none"
        className="stroke-current"
        strokeWidth="2.5"
        strokeLinecap="round"
      />
    </svg>
  );
}
