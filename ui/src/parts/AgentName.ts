import { createContext, useContext } from "react";

export const defaultAgentName = "Jammy";

export const AgentName = createContext(defaultAgentName);

export function useAgentName(): string {
  return useContext(AgentName);
}
