# JamJar

A self-hosted agent service: give it a job and it works on it in a sandbox. The decisions behind it are in [DECISIONS.md](DECISIONS.md).

So far this is the core program with its database, password sign-in, jobs, access to model providers and the agent loop, and a sandbox where the agent runs commands. Its web page sets the password, starts jobs and shows them working.

## Run

JamJar needs Docker Engine 28 or newer. Setup writes the settings file, `.env`, with a fresh random key; running it again keeps what is already there. Add a key for at least one model provider to that file, then start:

```sh
./scripts/setup.sh
docker compose up --build --detach
curl http://127.0.0.1:8080/healthz
```

The health address answers `ok` once the database is open and its numbered SQL files have been applied. Data is kept in the `jamjar_data` volume and job files in `jamjar_jobs`.

If Docker says an address range overlaps, change the two `subnet` lines in `docker-compose.yml`.

## Sign-in

Until a password is set, whoever reaches JamJar first sets it, so open <http://localhost:8080> and set yours straight after the first start.

A signed-in device stays signed in for 24 hours. Ten wrong passwords in five minutes pause password sign-in for everyone until the five minutes end.

JamJar must know the address you reach it at. It starts as `http://localhost:8080`. When you put a proxy in front, set the line `JAMJAR_PUBLIC_URL=https://your.address` in `.env` and restart.

## Models

JamJar reaches model providers through Bifrost. A hosted provider is on once its key is in `.env`, on the line named after it. Restart after changing one.

| Provider | Line in `.env` |
| --- | --- |
| anthropic | `ANTHROPIC_API_KEY` |
| openai | `OPENAI_API_KEY` |
| gemini | `GEMINI_API_KEY` |
| opencode-go | `OPENCODE_API_KEY` |
| openrouter | `OPENROUTER_API_KEY` |
| deepseek | `DEEPSEEK_API_KEY` |
| mistral | `MISTRAL_API_KEY` |
| groq | `GROQ_API_KEY` |
| xai | `XAI_API_KEY` |
| cohere | `COHERE_API_KEY` |
| cerebras | `CEREBRAS_API_KEY` |
| fireworks | `FIREWORKS_API_KEY` |
| perplexity | `PERPLEXITY_API_KEY` |
| nebius | `NEBIUS_API_KEY` |
| parasail | `PARASAIL_API_KEY` |
| huggingface | `HUGGINGFACE_API_KEY` |
| baseten | `BASETEN_API_KEY` |
| byteplus | `BYTEPLUS_API_KEY` |
| minimax | `MINIMAX_API_KEY` |
| kimchi | `KIMCHI_API_KEY` |
| sarvam | `SARVAM_API_KEY` |
| wafer | `WAFER_API_KEY` |

A model server on your own machines is on once its address is in `.env`. The address must start with `http://` or `https://`, or JamJar refuses to start.

| Provider | Line in `.env` |
| --- | --- |
| ollama | `OLLAMA_URL` |
| vllm | `VLLM_URL` |
| sgl (SGLang) | `SGLANG_URL` |

Inside JamJar the name `host.docker.internal` points at the server itself, so Ollama on the same machine is `OLLAMA_URL=http://host.docker.internal:11434`. The model server has to listen on an address Docker can reach, not only on 127.0.0.1. Only these three providers may call addresses on a private network.

Only OpenCode Go is checked against the real service. The others rest on Bifrost and on tests against a stand-in server. A model that cannot use tools fails its job with the provider's own message.

Jobs run on one default model, named as provider/model, such as `opencode-go/deepseek-v4.1-flash` or `ollama/qwen3`, and chosen in the page: on the first start, then in Settings. Pick a provider whose key or address is in `.env`, then one of its models. Where a provider gives no list, type the model's name. A job cannot be started until it is set.

When a model thinks before it answers, its thinking is stored with the reply and sent back on the job's later calls. The addresses below do not return it.

Up to three jobs run at once and the rest wait their turn. A run pauses after 50 model calls until you reply to the job. Jobs that were running when JamJar stopped carry on when it starts again.

## Live updates

A signed-in page follows every job over one WebSocket at `/api/live`. It carries each job and message in the same JSON as the job addresses, and the text of a reply or a command's output while it is still being written. The channel only sends; starting, answering and stopping a job stay ordinary requests.

## Sandbox

The agent has one tool, `run_command`. Each command runs in the sandbox container as its job's own user, in the job's own folder, for at most 120 seconds, and everything it started is stopped when it ends. The sandbox has no internet and can reach neither the core nor your server.

All jobs share the sandbox's 2 GB of memory, two processors and 512 processes. Job folders have no size limit of their own.

## Web access

A job has no internet connection. It reaches the web only by asking the core for a search or a page, and the core puts every one of those calls to a second model, the classifier, before it goes out. The classifier sees your messages in the job, the call, and the agent's reason for it, and answers whether the call fits what you asked for.

To switch web access on, name a model in `JAMJAR_CLASSIFIER_MODEL` in `.env`, written `provider/model` and from a provider whose key or address is also there, then run `docker compose up --detach`. Without one, jobs run without the web. A name the core cannot use stops it from starting.

- A refused call is not sent. The agent is told in one sentence what would fit and may try again.
- If its next web call is refused too, or the classifier gives no usable answer twice, the job waits for you to allow or deny that one call.
- The settings hold an off switch for web access and how strict the classifier is: lenient, balanced or strict.

Three containers do the work:

- `jamjar-web` is JamJar's own MCP server with two tools, `web_search` and `read_page`. Only the core can reach it.
- `jamjar-browser` is Chrome without a window. It has no internet connection of its own: everything a page loads goes through a guard in `jamjar-web`, which refuses any address that is not on the public internet. Each page opens in a fresh session.
- `jamjar-searxng` is [SearXNG](https://docs.searxng.org), which passes searches on to public search engines. Those engines see the search words and your server's address. SearXNG is licensed under the AGPL and runs unchanged.

A page has 30 seconds to load, and one page opens at a time. PDFs, downloads and pages behind a sign-in cannot be read.

## Test

```sh
gofmt -l cmd internal
go vet ./...
go test -race -count=1 ./...
go test -race -count=1 -exec sudo ./internal/sandboxd
```

Page reading is tested in a real browser when `JAMJAR_CHROMIUM` names a Chromium program, and skipped otherwise.

The last line runs the sandbox helper's tests as root, because they switch between job users; without root they are skipped.

The page is in `ui` and needs Node 26. Its browser tests start the real core with a throwaway database, so they need Go too:

```sh
cd ui
npm ci
npm run format:check
npm run lint
npm run typecheck
npm test
npx playwright install chromium
npm run test:browser
```

To check the running containers, their lock-down settings, what the sandbox can reach, and run one real job on OpenCode Go (needs Docker, `jq`, a fresh install with no password set yet and a key in `OPENCODE_API_KEY`, and writes `.env` if it is missing):

```sh
scripts/stack-check.sh
```
