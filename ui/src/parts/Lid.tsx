import type { ReactNode } from "react";
import type { JobStatus } from "../core/jobs";

const sizes = {
  small: "size-lid-sm",
  medium: "size-lid-md",
  heading: "size-lid-md wide:size-lid-lg",
};

const plate = (
  <>
    <circle cx="32" cy="32" r="31" className="fill-jam" />
    <circle
      cx="32"
      cy="32"
      r="25"
      fill="none"
      className="stroke-on-jam"
      strokeOpacity="0.45"
      strokeWidth="2"
    />
  </>
);

const drawings: Record<JobStatus, ReactNode> = {
  queued: (
    <circle
      cx="32"
      cy="32"
      r="28"
      fill="none"
      className="stroke-jam"
      strokeWidth="3"
      strokeDasharray="6 5"
    />
  ),
  running: (
    <>
      <circle cx="32" cy="32" r="31" className="fill-jam" />
      <circle
        cx="32"
        cy="32"
        r="24"
        fill="none"
        className="stroke-on-jam"
        strokeOpacity="0.35"
        strokeWidth="4"
      />
      <g className="origin-center animate-lid-turn">
        <path
          d="M32 8 A24 24 0 0 1 56 32"
          fill="none"
          className="stroke-on-jam"
          strokeWidth="4"
          strokeLinecap="round"
        />
      </g>
      <circle cx="32" cy="32" r="9" className="fill-lid-shade" />
    </>
  ),
  waiting: (
    <>
      {plate}
      <circle cx="32" cy="35" r="17" className="fill-lid-shade" />
      <circle cx="32" cy="31" r="17" className="fill-on-jam" />
      <path
        d="M32 21 V33"
        className="stroke-jam"
        strokeWidth="5"
        strokeLinecap="round"
      />
      <circle cx="32" cy="40.5" r="2.9" className="fill-jam" />
    </>
  ),
  done: (
    <>
      {plate}
      <path
        d="M21 33 L29 41 L44 24"
        fill="none"
        className="stroke-on-jam"
        strokeWidth="5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </>
  ),
  failed: (
    <>
      {plate}
      <path
        d="M23 23 L41 41 M41 23 L23 41"
        className="stroke-on-jam"
        strokeWidth="5"
        strokeLinecap="round"
      />
    </>
  ),
  stopped: (
    <>
      {plate}
      <rect
        x="23"
        y="23"
        width="18"
        height="18"
        rx="3"
        className="fill-on-jam"
      />
    </>
  ),
};

interface LidProps {
  status: JobStatus;
  size: keyof typeof sizes;
}

export function Lid({ status, size }: LidProps) {
  return (
    <svg
      className={`block flex-none ${sizes[size]}`}
      viewBox="0 0 64 64"
      aria-hidden="true"
    >
      {drawings[status]}
    </svg>
  );
}
