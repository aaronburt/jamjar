import { expect, test } from "vitest";
import { createLive, type Hearing } from "./live";

function fakeNetwork() {
  const sockets: Hearing[] = [];
  const waits: number[] = [];
  let due: (() => void) | undefined;
  const heard: unknown[] = [];
  const connection: string[] = [];
  let signedOut = 0;
  const live = createLive({
    connect: (hearing) => {
      sockets.push(hearing);
      return () => {};
    },
    wait: (milliseconds, then) => {
      waits.push(milliseconds);
      due = then;
      return () => {
        due = undefined;
      };
    },
    onEvent: (event) => heard.push(event),
    onConnected: () => connection.push("connected"),
    onLost: () => connection.push("lost"),
    onSignedOut: () => signedOut++,
  });
  return {
    live,
    sockets,
    waits,
    heard,
    connection,
    signedOut: () => signedOut,
    passTime: () => due?.(),
    latest: () => {
      const socket = sockets[sockets.length - 1];
      if (!socket) {
        throw new Error("Nothing has connected.");
      }
      return socket;
    },
  };
}

test("messages from the core are read and handed on", () => {
  const network = fakeNetwork();
  network.live.start();
  network.latest().opened();
  network.latest().message('{"type":"job","job":{"id":1}}');

  expect(network.connection).toEqual(["connected"]);
  expect(network.heard).toEqual([{ type: "job", job: { id: 1 } }]);
});

test("a dropped connection is tried again after longer and longer waits", () => {
  const network = fakeNetwork();
  network.live.start();
  for (let drop = 0; drop < 7; drop++) {
    network.latest().closed(1006);
    network.passTime();
  }

  expect(network.waits).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000]);
  expect(network.sockets).toHaveLength(8);
});

test("a connection that opens starts the waits over", () => {
  const network = fakeNetwork();
  network.live.start();
  network.latest().closed(1006);
  network.passTime();
  network.latest().opened();
  network.latest().closed(1013);

  expect(network.waits).toEqual([1000, 1000]);
  expect(network.connection).toEqual(["lost", "connected", "lost"]);
});

test("a channel closed because the session ended is not tried again", () => {
  const network = fakeNetwork();
  network.live.start();
  network.latest().closed(1008);

  expect(network.signedOut()).toBe(1);
  expect(network.waits).toEqual([]);
});

test("a channel that was stopped stays stopped", () => {
  const network = fakeNetwork();
  network.live.start();
  const socket = network.latest();
  network.live.stop();
  socket.closed(1000);

  expect(network.waits).toEqual([]);
  expect(network.connection).toEqual([]);
});
