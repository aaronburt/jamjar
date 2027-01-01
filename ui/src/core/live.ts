import type { LiveEvent } from "./jobs";

export interface Hearing {
  opened: () => void;
  message: (data: string) => void;
  closed: (code: number) => void;
}

interface LiveOptions {
  connect: (hearing: Hearing) => () => void;
  wait: (milliseconds: number, then: () => void) => () => void;
  onEvent: (event: LiveEvent) => void;
  onConnected: () => void;
  onLost: () => void;
  onSignedOut: () => void;
}

const firstWait = 1000;
const longestWait = 30_000;
const closedForPolicy = 1008;

export function createLive(options: LiveOptions) {
  let hearing: Hearing | undefined;
  let close: (() => void) | undefined;
  let cancelWait: (() => void) | undefined;
  let nextWait = firstWait;

  const open = () => {
    const current: Hearing = {
      opened() {
        nextWait = firstWait;
        options.onConnected();
      },
      message(data) {
        options.onEvent(JSON.parse(data) as LiveEvent);
      },
      closed(code) {
        if (hearing !== current) {
          return;
        }
        hearing = undefined;
        if (code === closedForPolicy) {
          options.onSignedOut();
          return;
        }
        options.onLost();
        cancelWait = options.wait(nextWait, open);
        nextWait = Math.min(nextWait * 2, longestWait);
      },
    };
    hearing = current;
    close = options.connect(current);
  };

  return {
    start: open,
    stop() {
      hearing = undefined;
      cancelWait?.();
      close?.();
    },
  };
}
