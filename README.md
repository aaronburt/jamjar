# JamJar

A self-hosted agent service: give it a job and it works on it in a sandbox. The decisions behind it are in [DECISIONS.md](DECISIONS.md).

So far this is the core program with its database, a health address, password sign-in, job records and access to model providers. There is no page yet, and nothing runs a job yet: a new job stays queued.

## Run

```sh
docker compose up --build --detach
curl http://127.0.0.1:8080/healthz
```

The health address answers `ok` once the database is open and its numbered SQL files have been applied. Data is kept in the `jamjar_data` volume.

## Sign-in

Until a password is set, whoever reaches JamJar first sets it, so set yours straight after the first start:

```sh
curl -X PUT http://127.0.0.1:8080/api/password \
  -H 'Content-Type: application/json' \
  -d '{"new_password":"at least fifteen characters"}'
```

A signed-in device stays signed in for 24 hours. Ten wrong passwords in five minutes pause password sign-in for everyone until the five minutes end.

JamJar must know the address you reach it at. It starts as `http://localhost:8080`. When you put a proxy in front, set the line `JAMJAR_PUBLIC_URL=https://your.address` in a `.env` file beside `docker-compose.yml` and restart.

## Models

JamJar reaches Anthropic, OpenAI and Gemini. A provider is on once its key is in the `.env` file beside `docker-compose.yml`; restart after changing it:

```
ANTHROPIC_API_KEY=
OPENAI_API_KEY=
GEMINI_API_KEY=
```

Jobs run on one default model, named as provider/model and changed without a restart through `PUT /api/settings`. A job cannot be started until it is set.

## Test

```sh
gofmt -l cmd internal
go vet ./...
go test -race -count=1 ./...
```

To check the running container and its lock-down settings (needs Docker):

```sh
scripts/stack-check.sh
```
