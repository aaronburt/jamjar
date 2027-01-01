import { once } from "node:events";
import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from "node:http";
import type { AddressInfo } from "node:net";

interface Reply {
  pieces: string[];
  steps?: { command: string; description?: string }[];
  before?: Promise<void>;
  beforeEnd?: Promise<void>;
}

interface Ran {
  pieces: string[];
  exitCode?: number;
  beforeEnd?: Promise<void>;
}

export interface StandIn {
  address: string;
  replies: Reply[];
  commands: Ran[];
  asked: unknown[];
  stop: () => Promise<void>;
}

export function gate() {
  const { promise: closed, resolve: open } = Promise.withResolvers<void>();
  return { closed, open };
}

async function bodyOf(request: IncomingMessage): Promise<unknown> {
  const pieces: Buffer[] = [];
  for await (const piece of request) {
    pieces.push(piece as Buffer);
  }
  return JSON.parse(Buffer.concat(pieces).toString());
}

async function answerAsModel(response: ServerResponse, reply: Reply) {
  await reply.before;
  response.writeHead(200, { "Content-Type": "text/event-stream" });
  const send = (delta: object, finish: string | null = null) =>
    response.write(
      `data: ${JSON.stringify({
        id: "reply",
        object: "chat.completion.chunk",
        created: 1,
        model: "test-model",
        choices: [{ index: 0, delta, finish_reason: finish }],
      })}\n\n`,
    );
  for (const piece of reply.pieces) {
    send({ role: "assistant", content: piece });
  }
  await reply.beforeEnd;
  const steps = reply.steps ?? [];
  if (steps.length > 0) {
    send({
      tool_calls: steps.map((step, index) => ({
        index,
        id: `call-${index}`,
        type: "function",
        function: { name: "run_command", arguments: JSON.stringify(step) },
      })),
    });
  }
  send({}, steps.length > 0 ? "tool_calls" : "stop");
  response.end("data: [DONE]\n\n");
}

async function answerAsSandbox(response: ServerResponse, ran: Ran) {
  response.writeHead(200, { "Content-Type": "application/x-ndjson" });
  for (const output of ran.pieces) {
    response.write(`${JSON.stringify({ output })}\n`);
  }
  await ran.beforeEnd;
  response.end(`${JSON.stringify({ exit_code: ran.exitCode ?? 0 })}\n`);
}

export async function startStandIn(): Promise<StandIn> {
  const replies: Reply[] = [];
  const commands: Ran[] = [];
  const asked: unknown[] = [];
  const server = createServer((request, response) => {
    void (async () => {
      const body = await bodyOf(request);
      if (request.url?.endsWith("/chat/completions")) {
        asked.push(body);
        const reply = replies.shift();
        if (reply) {
          await answerAsModel(response, reply);
          return;
        }
      } else {
        const ran = commands.shift();
        if (ran) {
          await answerAsSandbox(response, ran);
          return;
        }
      }
      response.writeHead(400, { "Content-Type": "application/json" });
      response.end('{"error":{"message":"The test gave no answer for this."}}');
    })();
  }).listen(0, "127.0.0.1");
  await once(server, "listening");
  const { port } = server.address() as AddressInfo;
  return {
    address: `http://127.0.0.1:${port}`,
    replies,
    commands,
    asked,
    async stop() {
      server.closeAllConnections();
      server.close();
      await once(server, "close");
    },
  };
}
