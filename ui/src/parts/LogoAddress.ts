import { createContext, useContext } from "react";

export const LogoAddress = createContext("");

export function useLogoAddress(): string {
  return useContext(LogoAddress);
}
