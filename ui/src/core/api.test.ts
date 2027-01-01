import { expect, test } from "vitest";
import { ApiError, createApi } from "./api";

function badGateway() {
  return Promise.resolve(
    new Response("<html>Bad gateway</html>", { status: 502 }),
  );
}

function answering(status: number, body?: unknown) {
  const calls: { address: string; init: RequestInit }[] = [];
  const fetcher = (address: string, init: RequestInit) => {
    calls.push({ address, init });
    return Promise.resolve(
      new Response(body === undefined ? null : JSON.stringify(body), {
        status,
      }),
    );
  };
  return { calls, api: createApi(fetcher) };
}

test("a call sends JSON to the address and returns the JSON answer", async () => {
  const { api, calls } = answering(200, { signed_in: true });

  const answer = await api.call("POST", "/api/session", { password: "p" });

  expect(answer).toEqual({ signed_in: true });
  expect(calls).toEqual([
    {
      address: "/api/session",
      init: {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: '{"password":"p"}',
      },
    },
  ]);
});

test("a call without a body sends none", async () => {
  const { api, calls } = answering(200, {});

  await api.call("GET", "/api/session");

  expect(calls[0]?.init).toEqual({ method: "GET" });
});

test("an answer with no content returns nothing", async () => {
  const { api } = answering(204);

  expect(await api.call("DELETE", "/api/session")).toBeUndefined();
});

test("a refusal is thrown with the core's code, status and wait", async () => {
  const { api } = answering(429, {
    error: {
      code: "too_many_attempts",
      message: "Too many wrong passwords.",
      retry_after_seconds: 252,
    },
  });

  const refusal = await api
    .call("POST", "/api/session", { password: "p" })
    .catch((error: unknown) => error);

  expect(refusal).toBeInstanceOf(ApiError);
  expect(refusal).toMatchObject({
    status: 429,
    code: "too_many_attempts",
    retryAfterSeconds: 252,
  });
});

test("a refusal that is not the core's JSON is thrown as an unreadable answer", async () => {
  const refusal = await createApi(badGateway)
    .call("GET", "/api/session")
    .catch((error: unknown) => error);

  expect(refusal).toMatchObject({ status: 502, code: "unreadable_answer" });
});
