# JamJar

A self-hosted agent service: give it a job and it works on it in a sandbox. The decisions behind it are in [DECISIONS.md](DECISIONS.md).

So far this is the core program with its database, password sign-in, jobs, access to model providers and the agent loop, and a sandbox where the agent runs commands. There is no page yet: everything goes through the addresses below.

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

Until a password is set, whoever reaches JamJar first sets it, so set yours straight after the first start:

```sh
curl -X PUT http://127.0.0.1:8080/api/password \
  -H 'Content-Type: application/json' \
  -d '{"new_password":"at least fifteen characters"}'
```

A signed-in device stays signed in for 24 hours. Ten wrong passwords in five minutes pause password sign-in for everyone until the five minutes end.

JamJar must know the address you reach it at. It starts as `http://localhost:8080`. When you put a proxy in front, set the line `JAMJAR_PUBLIC_URL=https://your.address` in `.env` and restart.

## Models

JamJar reaches Anthropic, OpenAI, Gemini and OpenCode Go. A provider is on once its key is in `.env`; restart after changing it:

```
ANTHROPIC_API_KEY=
OPENAI_API_KEY=
GEMINI_API_KEY=
OPENCODE_API_KEY=
```

Jobs run on one default model, named as provider/model, such as `opencode-go/deepseek-v4.1-flash`, and changed without a restart through `PUT /api/settings`. A job cannot be started until it is set.

When a model thinks before it answers, its thinking is stored with the reply and sent back on the job's later calls. The addresses below do not return it.

Up to three jobs run at once and the rest wait their turn. A run pauses after 50 model calls until you reply to the job. Jobs that were running when JamJar stopped carry on when it starts again.

## Live updates

A signed-in page follows every job over one WebSocket at `/api/live`. It carries each job and message in the same JSON as the job addresses, and the text of a reply or a command's output while it is still being written. The channel only sends; starting, answering and stopping a job stay ordinary requests.

## Sandbox

The agent has one tool, `run_command`. Each command runs in the sandbox container as its job's own user, in the job's own folder, for at most 120 seconds, and everything it started is stopped when it ends. The sandbox has no internet and can reach neither the core nor your server.

All jobs share the sandbox's 2 GB of memory, two processors and 512 processes. Job folders have no size limit of their own.

## Test

```sh
gofmt -l cmd internal
go vet ./...
go test -race -count=1 ./...
go test -race -count=1 -exec sudo ./internal/sandboxd
```

The last line runs the sandbox helper's tests as root, because they switch between job users; without root they are skipped.

To check the running containers, their lock-down settings and what the sandbox can reach (needs Docker and `jq`, and writes `.env` if it is missing):

```sh
scripts/stack-check.sh
```
