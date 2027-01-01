#!/usr/bin/env bash
set -euo pipefail

container=jamjar-core
health_url=http://127.0.0.1:8080/healthz

expect() {
  local label=$1 format=$2 wanted=$3 actual
  actual=$(docker inspect --format "$format" "$container")
  if [[ "$actual" != "$wanted" ]]; then
    echo "FAIL $label: wanted '$wanted', got '$actual'" >&2
    exit 1
  fi
  echo "ok   $label: $actual"
}

docker compose up --build --detach

answer=""
for _ in $(seq 1 30); do
  if answer=$(curl --silent --fail --max-time 2 "$health_url"); then
    break
  fi
  sleep 1
done
if [[ "$answer" != "ok" ]]; then
  echo "FAIL health address: wanted 'ok', got '$answer'" >&2
  docker compose logs
  exit 1
fi
echo "ok   health address: $answer"

session=$(curl --silent --fail --max-time 5 http://127.0.0.1:8080/api/session)
if [[ "$session" != '{"password_set":false,"signed_in":false}' ]]; then
  echo "FAIL sign-in status on a fresh install: got '$session'" >&2
  docker compose logs
  exit 1
fi
echo "ok   sign-in status on a fresh install: $session"

expect "read-only file system" '{{.HostConfig.ReadonlyRootfs}}' true
expect "special rights dropped" '{{.HostConfig.CapDrop}}' '[ALL]'
expect "no gaining rights" '{{.HostConfig.SecurityOpt}}' '[no-new-privileges:true]'
expect "memory limit" '{{.HostConfig.Memory}}' 536870912
expect "process limit" '{{.HostConfig.PidsLimit}}' 128
expect "restart rule" '{{.HostConfig.RestartPolicy.Name}}' unless-stopped
expect "memory-only /tmp" '{{index .HostConfig.Tmpfs "/tmp"}}' 'size=64m,noexec,nosuid,nodev'
expect "published on loopback only" '{{range $port, $bindings := .HostConfig.PortBindings}}{{range $bindings}}{{$port}}={{.HostIp}}:{{.HostPort}} {{end}}{{end}}' '8080/tcp=127.0.0.1:8080 '
expect "unprivileged user" '{{.Config.User}}' 65532
