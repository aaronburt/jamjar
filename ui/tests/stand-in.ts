import { once } from "node:events";
import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from "node:http";
import type { AddressInfo } from "node:net";

interface Reply {
  thinking?: string[];
  afterThinking?: Promise<void>;
  pieces: string[];
  steps?: { command: string; description?: string }[];
  webCalls?: { tool: string; arguments: Record<string, string> }[];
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
  verdicts: string[];
  judged: unknown[];
  webAnswers: string[];
  webCalls: unknown[];
  files: { name: string; text: string }[];
  removedFolders: string[];
  models: { names: string[] | undefined };
  stop: () => Promise<void>;
}

export function gate() {
  const { promise: closed, resolve: open } = Promise.withResolvers<void>();
  return { closed, open };
}

async function textOf(request: IncomingMessage): Promise<string> {
  const pieces: Buffer[] = [];
  for await (const piece of request) {
    pieces.push(piece as Buffer);
  }
  return Buffer.concat(pieces).toString();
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
  for (const piece of reply.thinking ?? []) {
    send({ role: "assistant", reasoning_content: piece });
  }
  await reply.afterThinking;
  for (const piece of reply.pieces) {
    send({ role: "assistant", content: piece });
  }
  await reply.beforeEnd;
  const steps = [
    ...(reply.steps ?? []).map((step) => ({
      name: "run_command",
      arguments: JSON.stringify(step),
    })),
    ...(reply.webCalls ?? []).map((call) => ({
      name: call.tool,
      arguments: JSON.stringify(call.arguments),
    })),
  ];
  if (steps.length > 0) {
    send({
      tool_calls: steps.map((step, index) => ({
        index,
        id: `call-${index}`,
        type: "function",
        function: step,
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

const webTools = ["web_search", "read_page"].map((name) => ({
  name,
  description: name,
  inputSchema: { type: "object", properties: {}, required: [] },
}));

interface WebRequest {
  id?: number;
  method: string;
  params: { name: string; protocolVersion: string };
}

function answerAsWeb(
  response: ServerResponse,
  { id, method, params }: WebRequest,
  webCalls: unknown[],
  webAnswers: string[],
) {
  if (id === undefined) {
    response.writeHead(202).end();
    return;
  }
  const answer = () => {
    switch (method) {
      case "initialize":
        return {
          result: {
            protocolVersion: params.protocolVersion,
            capabilities: { tools: {} },
            serverInfo: { name: "stand-in", version: "1" },
          },
        };
      case "tools/list":
        return { result: { tools: webTools } };
      case "tools/call": {
        webCalls.push(params);
        const text = webAnswers.shift() ?? "";
        return { result: { content: [{ type: "text", text }] } };
      }
    }
    return { error: { code: -32601, message: `There is no ${method}.` } };
  };
  response.writeHead(200, { "Content-Type": "application/json" });
  response.end(JSON.stringify({ jsonrpc: "2.0", id, ...answer() }));
}

export const checkerModel = "checker";

export async function startStandIn(): Promise<StandIn> {
  const replies: Reply[] = [];
  const commands: Ran[] = [];
  const asked: unknown[] = [];
  const verdicts: string[] = [];
  const judged: unknown[] = [];
  const webAnswers: string[] = [];
  const webCalls: unknown[] = [];
  const files: StandIn["files"] = [];
  const removedFolders: string[] = [];
  const models: StandIn["models"] = { names: ["other", "test-model"] };
  const server = createServer((request, response) => {
    void (async () => {
      if (request.url?.endsWith("/models")) {
        if (models.names === undefined) {
          response.writeHead(500, { "Content-Type": "application/json" });
          response.end('{"error":{"message":"No list today."}}');
          return;
        }
        response.writeHead(200, { "Content-Type": "application/json" });
        response.end(
          JSON.stringify({ data: models.names.map((id) => ({ id })) }),
        );
        return;
      }
      if (request.method === "DELETE") {
        removedFolders.push(request.url ?? "");
        response.writeHead(200).end();
        return;
      }
      if (request.method !== "POST") {
        response.writeHead(405).end();
        return;
      }
      const text = await textOf(request);
      if (request.url?.startsWith("/files?")) {
        const name = new URLSearchParams(request.url.split("?")[1]).get("name");
        files.push({ name: name ?? "", text });
        response.writeHead(200, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ name }));
        return;
      }
      const body: unknown = JSON.parse(text);
      if (request.url === "/") {
        answerAsWeb(response, body as WebRequest, webCalls, webAnswers);
        return;
      }
      if ((body as { model?: string }).model === checkerModel) {
        judged.push(body);
        await answerAsModel(response, {
          pieces: [verdicts.shift() ?? "No verdict"],
        });
        return;
      }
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
    })().catch((error: unknown) => {
      if (request.complete) {
        throw error;
      }
    });
  }).listen(0, "127.0.0.1");
  await once(server, "listening");
  const { port } = server.address() as AddressInfo;
  return {
    address: `http://127.0.0.1:${port}`,
    replies,
    commands,
    asked,
    verdicts,
    judged,
    webAnswers,
    webCalls,
    files,
    removedFolders,
    models,
    async stop() {
      server.closeAllConnections();
      server.close();
      await once(server, "close");
    },
  };
}
