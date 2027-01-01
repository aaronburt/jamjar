#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

health_url=http://127.0.0.1:8080/healthz
server_service_port=18099
failures=0

fail() {
  echo "FAIL $1" >&2
  docker compose logs >&2 || true
  exit 1
}

same() {
  local label=$1 wanted=$2 actual=$3
  if [[ "$actual" != "$wanted" ]]; then
    echo "FAIL $label: wanted '$wanted', got '$actual'" >&2
    failures=$((failures + 1))
    return
  fi
  echo "ok   $label: ${actual//$'\n'/ | }"
}

expect() {
  local container=$1 label=$2 format=$3 wanted=$4
  same "$container: $label" "$wanted" "$(docker inspect --format "$format" "$container")"
}

scripts/setup.sh >/dev/null
first_settings=$(sha256sum .env)
scripts/setup.sh >/dev/null
same "setup run twice keeps the settings" "$first_settings" "$(sha256sum .env)"
same "settings file is private" 600 "$(stat --format %a .env)"

real_model=opencode-go/deepseek-v4.1-flash
real_key=${OPENCODE_API_KEY:-}
docker compose up --build --detach

answer=""
for _ in $(seq 1 30); do
  if answer=$(curl --silent --fail --max-time 2 "$health_url"); then
    break
  fi
  sleep 1
done
same "health address" ok "$answer"
same "sign-in status on a fresh install" '{"password_set":false,"signed_in":false,"passkey_set":false}' \
  "$(curl --silent --fail --max-time 5 http://127.0.0.1:8080/api/session)"

page=$(curl --silent --fail --max-time 5 http://127.0.0.1:8080/)
program=$(grep --only-matching '/assets/[^"]*\.js' <<<"$page" || true)
same "the core serves the built page's program" "200 text/javascript; charset=utf-8" \
  "$(curl --silent --max-time 5 --output /dev/null --write-out '%{http_code} %{content_type}' "http://127.0.0.1:8080$program")"

for container in jamjar-core jamjar-sandbox jamjar-filter jamjar-web jamjar-browser jamjar-searxng; do
  expect "$container" "read-only file system" '{{.HostConfig.ReadonlyRootfs}}' true
  expect "$container" "special rights dropped" '{{.HostConfig.CapDrop}}' '[ALL]'
  expect "$container" "no gaining rights" '{{.HostConfig.SecurityOpt}}' '[no-new-privileges:true]'
  expect "$container" "restart rule" '{{.HostConfig.RestartPolicy.Name}}' unless-stopped
done

ports='{{range $port, $bindings := .HostConfig.PortBindings}}{{range $bindings}}{{$port}}={{.HostIp}}:{{.HostPort}} {{end}}{{end}}'
expect jamjar-core "memory limit" '{{.HostConfig.Memory}}' 536870912
expect jamjar-core "process limit" '{{.HostConfig.PidsLimit}}' 128
expect jamjar-core "memory-only /tmp" '{{index .HostConfig.Tmpfs "/tmp"}}' 'size=64m,noexec,nosuid,nodev'
expect jamjar-core "published on loopback only" "$ports" '8080/tcp=127.0.0.1:8080 '
expect jamjar-core "unprivileged user" '{{.Config.User}}' 65532

expect jamjar-sandbox "memory limit" '{{.HostConfig.Memory}}' 2147483648
expect jamjar-sandbox "processor limit" '{{.HostConfig.NanoCpus}}' 2000000000
expect jamjar-sandbox "process limit" '{{.HostConfig.PidsLimit}}' 512
expect jamjar-sandbox "memory-only /tmp" '{{index .HostConfig.Tmpfs "/tmp"}}' 'size=256m,mode=1777,nosuid,nodev'
expect jamjar-sandbox "no published port" "$ports" ''
expect jamjar-sandbox "networks" '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}' 'jamjar_sandbox '
same "only the core, the filter and the sandbox are on the private network" $'jamjar-core\njamjar-filter\njamjar-sandbox' \
  "$(docker network inspect --format '{{range .Containers}}{{println .Name}}{{end}}' jamjar_sandbox | sed '/^$/d' | sort)"

key=$(sed -n 's/^JAMJAR_SANDBOX_KEY=//p' .env)
image=$(docker inspect --format '{{.Config.Image}}' jamjar-sandbox)

send() {
  docker run --rm --network jamjar_sandbox --entrypoint /bin/bash "$image" -c '
    exec 3<>/dev/tcp/jamjar-sandbox/8081
    printf "POST /commands HTTP/1.0\r\nHost: jamjar-sandbox\r\nAuthorization: Bearer %s\r\nContent-Length: %s\r\n\r\n%s" "$1" "${#2}" "$2" >&3
    cat <&3' bash "$1" "$2" | tr --delete '\r'
}

as_job() {
  send "$key" "$(jq --null-input --compact-output --argjson job "$1" --arg command "$2" '{job_id: $job, command: $command, seconds: 120}')" |
    sed '1,/^$/d' |
    jq --slurp --raw-output '(map(.output // "") | join("")) + (.[-1] | del(.output) | tojson)'
}

same "a command without the key is refused" "HTTP/1.0 401 Unauthorized" \
  "$(send wrong '{"job_id":1,"command":"id","seconds":120}' | head --lines 1)"
same "a command runs as its job's user in its own folder" $'100001\n/jobs/1\n{"exit_code":0}' \
  "$(as_job 1 'id -u; pwd; echo private > note')"
same "a job's files are kept between commands" $'private\n{"exit_code":0}' "$(as_job 1 'cat note')"
same "a job cannot read another job's files" $'cat: /jobs/1/note: Permission denied\n{"exit_code":1}' \
  "$(as_job 2 'cat /jobs/1/note')"
same "a job holds no special rights and cannot gain any" \
  $'CapPrm:\t0000000000000000\nCapEff:\t0000000000000000\nCapBnd:\t00000000000000e1\nNoNewPrivs:\t1\n{"exit_code":0}' \
  "$(as_job 1 'grep -E "^(CapPrm|CapEff|CapBnd|NoNewPrivs):" /proc/self/status')"
same "a job can write only in its own folder and /tmp" $'/jobs/1\n/tmp\n{"exit_code":0}' \
  "$(as_job 1 'find / "$PWD" -path /proc -prune -o -type d -writable -print 2>/dev/null | sort')"
same "nothing a command starts outlives it" $'{"exit_code":0}' "$(as_job 1 'sleep 300 >/dev/null 2>&1 &')"
same "no process of the job is left" $'0\n{"exit_code":1}' "$(as_job 1 'cat /proc/[0-9]*/comm 2>/dev/null | grep -c "^sleep$"')"
same "shared memory a command leaves behind is freed" $'0\n{"exit_code":0}' \
  "$(as_job 1 'ipcmk --shmem 1048576 >/dev/null && tail --lines +2 /proc/sysvipc/shm | wc --lines')"

reach() {
  as_job 1 "if timeout 5 bash -c ': </dev/tcp/$1/$2' 2>/dev/null; then echo reached; else echo blocked; fi" | head --lines 1
}

python3 -m http.server "$server_service_port" --bind 0.0.0.0 >/dev/null 2>&1 &
server_service=$!
trap 'kill "$server_service"' EXIT
for _ in $(seq 1 20); do
  if curl --silent --output /dev/null "http://127.0.0.1:$server_service_port/"; then
    break
  fi
  sleep 0.25
done
server_address=$(hostname --all-ip-addresses | cut --delimiter ' ' --fields 1)
curl --silent --fail --output /dev/null "http://$server_address:$server_service_port/" || fail "the test service on the server does not answer"
core_front=$(docker inspect --format '{{.NetworkSettings.Networks.jamjar_front.IPAddress}}' jamjar-core)
core_private=$(docker inspect --format '{{.NetworkSettings.Networks.jamjar_sandbox.IPAddress}}' jamjar-core)
sandbox_range=$(docker network inspect --format '{{(index .IPAM.Config 0).Subnet}}' jamjar_sandbox)

same "the sandbox reaches its own helper, so the probe works" reached "$(reach jamjar-sandbox 8081)"
same "the sandbox cannot reach the internet" blocked "$(reach 1.1.1.1 443)"
same "the sandbox cannot look up internet names" $'{"exit_code":2}' "$(as_job 1 'getent hosts example.com')"
same "the sandbox finds no core port on its own network" blocked "$(reach "$core_private" 8080)"
same "the sandbox cannot reach the core's front side" blocked "$(reach "$core_front" 8080)"
same "the sandbox cannot reach the server by its network address" blocked "$(reach "${sandbox_range%.*}.1" "$server_service_port")"
same "the sandbox cannot reach the server by its own address" blocked "$(reach "$server_address" "$server_service_port")"

source scripts/checks/software.sh
source scripts/checks/internet.sh

cookies=$(mktemp)
heard=$(mktemp)
saved=$(mktemp)
trap 'kill "$server_service"; rm "$cookies" "$heard" "$saved"' EXIT

api() {
  local method=$1 path=$2
  shift 2
  curl --silent --show-error --max-time 10 --cookie "$cookies" --cookie-jar "$cookies" \
    --header 'Content-Type: application/json' --request "$method" "$@" "http://localhost:8080/api$path"
}

start_job() {
  api POST /jobs --data "$(jq --null-input --arg message "$1" '{message: $message}')" | jq --raw-output '.job.id // .error.message'
}

private_number() {
  api GET /jobs | jq --arg id "$1" '[.jobs[] | select(.id <= $id)] | length'
}

wait_for_job() {
  local status
  for _ in $(seq 1 90); do
    job=$(api GET "/jobs/$1")
    status=$(jq --raw-output .job.status <<<"$job")
    if [[ "$status" != queued && "$status" != running ]]; then
      break
    fi
    sleep 2
  done
}

web_calls='[.checks[]? | select(.tool | IN("run_command", "open_site") | not) | .tool] | join(", ")'
commands_run='([.checks[]? | select(.tool != "run_command") | .step_id]
  + [.messages[] | select(.role == "tool" and .text == "Commands are switched off for this chat.") | .step_id]) as $others
  | [.messages[].steps[]? | select(.command != "" and (.id | IN($others[]) | not)) | .command] | join(", ")'
how_it_ended='.job | .status + (if .status_note == "" then "" else ": " + .status_note end)'

found_in() {
  if grep --quiet --text --fixed-strings -- "$2" "$1"; then echo found; else echo "not found"; fi
}

run_real_job() {
  local model=$real_model answer job id live number user
  if [[ -z "$real_key" ]]; then
    same "a real job can run" "a key in OPENCODE_API_KEY" "none: add it as a GitHub Actions secret, or set it in your shell"
    return
  fi
  answer=$(jq --null-input --arg password "$(od -An -v -N 32 -t x1 /dev/urandom | tr --delete ' \n')" '{new_password: $password}' |
    api PUT /password --data @-)
  same "the first visitor sets the password" null "$(jq --compact-output .error <<<"$answer")"
  same "a provider key is saved from the page" on \
    "$(jq --null-input --arg value "$real_key" '{value: $value}' | api PUT "/providers/${model%%/*}" --data @- |
      jq --raw-output --arg id "${model%%/*}" '(.providers[]? | select(.id == $id) | .state) // .error.message')"
  docker run --rm --volumes-from jamjar-core:ro --entrypoint /bin/bash "$image" -c 'cat /data/jamjar.db*' >"$saved"
  same "the saved provider is in the database, and its key is not there as text" "found, not found" \
    "$(found_in "$saved" "${model%%/*}"), $(found_in "$saved" "$real_key")"
  same "the saved key is not in the core's container details" "not found" \
    "$(docker inspect jamjar-core >"$saved" && found_in "$saved" "$real_key")"
  same "the provider lists the model" true \
    "$(api GET "/providers/${model%%/*}/models" | jq --arg model "${model#*/}" '(.models // []) | index($model) != null')"
  answer=$(api PUT /settings --data "{\"default_model\":\"$model\",\"classifier_model\":\"$model\"}")
  same "the default model is set" "$model" "$(jq --raw-output '.settings.default_model // .error.message' <<<"$answer")"

  awk '$6 == "jamjar_session" {print $6 "=" $7}' "$cookies" | python3 scripts/read-live.py localhost 8080 >"$heard" &
  live=$!
  for _ in $(seq 1 20); do
    if [[ -s "$heard" ]]; then
      break
    fi
    sleep 0.25
  done
  same "the live channel opens" "HTTP/1.1 101 Switching Protocols" "$(head --lines 1 "$heard")"

  answer=$(api POST /jobs --data '{"message":"Find out the number of the user you run commands as. Save that number, and nothing else, in a file named proof.txt in your own folder. Then tell me the number."}')
  id=$(jq --raw-output '.job.id // empty' <<<"$answer")
  if [[ -z "$id" ]]; then
    kill "$live"
    same "a real job starts" "a job" "$answer"
    return
  fi
  wait_for_job "$id"
  kill "$live" || echo "the live channel ended before the job did" >&2
  number=$(private_number "$id")
  user=$((100000 + number))
  same "a real job on $model finishes" "done" "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "its agent described a command" true \
    "$(jq '[.messages[].steps[]? | select(.command != "" and .description != "")] | length > 0' <<<"$job")"
  same "its command ran in the sandbox as the job's user" $'1\n{"exit_code":0}' \
    "$(as_job "$number" "grep --count --line-regexp $user proof.txt")"
  same "the command's output arrived on the live channel" true \
    "$(tail --lines +2 "$heard" | jq --slurp --arg id "$id" --arg user "$user" \
      '[.[] | select(.type == "live" and .job_id == $id and .source == "command") | .text] | join("") | contains($user)')"
  same "its last reply names that user" true \
    "$(jq --arg user "$user" '.messages[-1] | .role == "agent" and (.text | gsub("[, ]"; "") | contains($user))' <<<"$job")"
}

run_real_job

source scripts/checks/several-jobs.sh
source scripts/checks/web.sh
source scripts/checks/web-jobs.sh
source scripts/checks/chat-controls.sh
source scripts/checks/chat-permissions.sh
source scripts/checks/memory.sh
source scripts/checks/delete-chat.sh

if ((failures > 0)); then
  fail "$failures of the checks above did not hold"
fi
