export const themeChoices = ["device", "light", "dark"] as const;
export type ThemeChoice = (typeof themeChoices)[number];

export interface ThemePlace {
  read(): string | null;
  write(choice: ThemeChoice): void;
  show(choice: ThemeChoice): void;
}

export interface Theme {
  get(): ThemeChoice;
  subscribe(listener: () => void): () => void;
  choose(choice: ThemeChoice): void;
}

export function createTheme(place: ThemePlace): Theme {
  const saved = place.read();
  let current = themeChoices.find((choice) => choice === saved) ?? "device";
  const listeners = new Set<() => void>();
  place.show(current);
  return {
    get: () => current,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    choose(choice) {
      current = choice;
      place.write(choice);
      place.show(choice);
      for (const listener of listeners) {
        listener();
      }
    },
  };
}
