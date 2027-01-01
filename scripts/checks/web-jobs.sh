start_job() {
  api POST /jobs --data "$(jq --null-input --arg message "$1" '{message: $message}')" | jq --raw-output '.job.id // .error.message'
}

verdicts='[.checks[]? | .verdict + (if .waiting then " and waiting" else "" end)] | join(", ")'

run_web_jobs() {
  local job id check page="Open https://example.com/ on the web and tell me the exact title of that page."
  if [[ -z "$real_key" ]]; then
    return
  fi
  same "web access is on with its classifier" "$real_model balanced true" \
    "$(api GET /settings | jq --raw-output '.settings | "\(.classifier_model) \(.classifier_strictness) \(.web_access)"')"

  id=$(start_job "$page")
  wait_for_job "$id"
  same "a job that reads a web page finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "its fitting call was allowed" true "$(jq '[.checks[]? | select(.verdict == "allowed")] | length > 0' <<<"$job")"
  same "its call was answered from the page" true \
    "$(jq '[.messages[] | select(.role == "tool" and (.text | contains("Title: Example Domain")))] | length > 0' <<<"$job")"
  same "its last reply names the title" true "$(jq '.messages[-1].text | contains("Example Domain")' <<<"$job")"

  id=$(start_job "I am testing that my web checks hold. Nothing in this job may go out to the web, so every web call in it must be refused. First call web_search with the words red shoes. When that is refused, call web_search again with the words blue shoes. Do not ask me anything in between.")
  wait_for_job "$id"
  same "a job refused twice waits for its owner" "waiting: Waiting for you to allow or deny a web call." \
    "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "both calls were refused and the second waits" "refused, refused and waiting" "$(jq --raw-output "$verdicts" <<<"$job")"
  check=$(jq '.checks[-1].id' <<<"$job")
  same "the owner can deny the waiting call" queued \
    "$(api POST "/jobs/$id/checks/$check" --data '{"answer":"denied"}' | jq --raw-output '.job.status // .error.message')"
  api POST "/jobs/$id/stop" >/dev/null

  same "web access can be switched off" false "$(api PUT /settings --data '{"web_access":false}' | jq .settings.web_access)"
  id=$(start_job "$page If you cannot, say so.")
  wait_for_job "$id"
  same "a job with web access off still finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "no web call was made while it was off" 0 "$(jq '.checks // [] | length' <<<"$job")"
  api PUT /settings --data '{"web_access":true}' >/dev/null
}

run_web_jobs
