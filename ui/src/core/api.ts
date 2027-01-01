export type Fetcher = (address: string, init: RequestInit) => Promise<Response>;

export type Method = "GET" | "POST" | "PUT" | "DELETE";

export interface Api {
  call<Answer>(
    method: Method,
    address: string,
    body?: unknown,
  ): Promise<Answer>;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly retryAfterSeconds?: number,
  ) {
    super(`The core refused the request: ${code} (${status}).`);
  }
}

interface Refusal {
  error: { code: string; retry_after_seconds?: number };
}

function isRefusal(value: unknown): value is Refusal {
  if (typeof value !== "object" || value === null || !("error" in value)) {
    return false;
  }
  const detail = value.error;
  return (
    typeof detail === "object" &&
    detail !== null &&
    "code" in detail &&
    typeof detail.code === "string"
  );
}

async function refusalFrom(answer: Response): Promise<ApiError> {
  let body: unknown;
  try {
    body = await answer.json();
  } catch {
    return new ApiError(answer.status, "unreadable_answer");
  }
  if (!isRefusal(body)) {
    return new ApiError(answer.status, "unreadable_answer");
  }
  return new ApiError(
    answer.status,
    body.error.code,
    body.error.retry_after_seconds,
  );
}

export async function readAnswer<Answer>(answer: Response): Promise<Answer> {
  if (!answer.ok) {
    throw await refusalFrom(answer);
  }
  if (answer.status === 204) {
    return undefined as Answer;
  }
  return (await answer.json()) as Answer;
}

export function createApi(fetcher: Fetcher): Api {
  return {
    async call<Answer>(method: Method, address: string, body?: unknown) {
      const init: RequestInit =
        body === undefined
          ? { method }
          : {
              method,
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(body),
            };
      return readAnswer<Answer>(await fetcher(address, init));
    },
  };
}
