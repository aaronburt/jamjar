import { BrainIcon, type Icon, type IconProps } from "@phosphor-icons/react";
import { useId, type RefAttributes } from "react";

const slash = { x1: 40, y1: 32, x2: 216, y2: 224 };

export const BrainSlashIcon = (({
  className,
  "aria-hidden": hidden,
}: IconProps & RefAttributes<SVGSVGElement>) => {
  const gap = useId();
  return (
    <svg
      viewBox="0 0 256 256"
      fill="currentColor"
      className={className}
      aria-hidden={hidden}
    >
      <mask
        id={gap}
        maskUnits="userSpaceOnUse"
        x="0"
        y="0"
        width="256"
        height="256"
      >
        <rect width="256" height="256" fill="white" />
        <line {...slash} stroke="black" strokeWidth="60" />
      </mask>
      <g mask={`url(#${gap})`}>
        <BrainIcon weight="bold" size={256} />
      </g>
      <line
        {...slash}
        stroke="currentColor"
        strokeWidth="24"
        strokeLinecap="round"
      />
    </svg>
  );
}) as Icon;
