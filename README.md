# JamJar

A self-hosted agent service: give it a job and it works on it in a sandbox. The decisions behind it are in [DECISIONS.md](DECISIONS.md).

So far this is the bare skeleton: the core program, its database and a health address.

## Run

```sh
docker compose up --build --detach
curl http://127.0.0.1:8080/healthz
```

The health address answers `ok` once the database is open and its numbered SQL files have been applied. Data is kept in the `jamjar_data` volume.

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
