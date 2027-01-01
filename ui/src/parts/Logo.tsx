import jar from "../theme/logo.svg";

const sizes = {
  bar: "size-8",
  entry: "size-16",
};

interface LogoProps {
  size: keyof typeof sizes;
  own?: string;
}

export function Logo({ size, own }: LogoProps) {
  return (
    <img
      src={own || jar}
      alt=""
      className={`flex-none object-contain ${sizes[size]}`}
    />
  );
}
