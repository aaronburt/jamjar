import { createContext, useContext } from "react";

export const defaultServiceName = "JamJar";

export const ServiceName = createContext(defaultServiceName);

export function useServiceName(): string {
  return useContext(ServiceName);
}
