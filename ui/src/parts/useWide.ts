import { useSyncExternalStore } from "react";

export const wideScreen = "(min-width: 56rem)";

const screen = window.matchMedia(wideScreen);

const subscribe = (listener: () => void) => {
  screen.addEventListener("change", listener);
  return () => screen.removeEventListener("change", listener);
};

export function useWide(): boolean {
  return useSyncExternalStore(subscribe, () => screen.matches);
}
