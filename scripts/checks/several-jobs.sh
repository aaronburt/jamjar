statuses() {
  api GET /jobs | jq --raw-output '[.jobs[] | select(.id | IN($ARGS.positional[]))] | sort_by(.id) | map(.status) | join(" ")' --args "$@"
}

eventually() {
  local label=$1 wanted=$2 seconds=$3 actual
  shift 3
  for _ in $(seq 1 "$seconds"); do
    actual=$("$@")
    if [[ "$actual" == "$wanted" ]]; then
      break
    fi
    sleep 1
  done
  same "$label" "$wanted" "$actual"
}

is_sleeping() {
  api GET "/jobs/$1" | jq '[.messages[].steps[]? | select(.command | contains("sleep 30"))] | length > 0'
}

run_several_jobs() {
  local first second third fourth asking wait_first="Run the command: sleep 30. When it has finished, tell me you are done."
  if [[ -z "$real_key" ]]; then
    return
  fi
  first=$(start_job "Run two commands, both planned in your first reply. First: sleep 30. Second: echo planned > plan.txt. Then tell me you are done.")
  second=$(start_job "$wait_first")
  third=$(start_job "$wait_first")
  fourth=$(start_job "$wait_first")
  eventually "of four jobs three work and one queues" "running running running queued" 10 statuses "$first" "$second" "$third" "$fourth"
  same "a working job can be marked as done" "done" "$(api POST "/jobs/$second/done" | jq --raw-output '.job.status // .error.message')"
  eventually "the queued job starts in the free place" running 10 statuses "$fourth"
  same "the job marked as done shows as done in the list" "done" "$(statuses "$second")"

  eventually "the first job starts its first step" true 60 is_sleeping "$first"
  api POST "/jobs/$first/messages" --data '{"message":"Change of plan. Do not write plan.txt. Write the word changed to a file named change.txt instead."}' >/dev/null
  wait_for_job "$first"
  same "the redirected job finishes" "done" "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "the message changed its next step" $'changed\nno plan.txt\n{"exit_code":0}' \
    "$(as_job "$(private_number "$first")" 'cat change.txt; if [ -e plan.txt ]; then echo plan.txt is there; else echo no plan.txt; fi')"
  api POST "/jobs/$third/done" >/dev/null
  api POST "/jobs/$fourth/done" >/dev/null

  asking=$(start_job "First ask me which colour I like best, and wait for my answer. Do not guess it. Then reply with that colour and nothing else.")
  wait_for_job "$asking"
  same "a job with a question waits for its owner" waiting "$(jq --raw-output "$how_it_ended" <<<"$job")"
  api POST "/jobs/$asking/messages" --data '{"message":"Teal"}' >/dev/null
  wait_for_job "$asking"
  same "the answer lets it finish" "done, true" \
    "$(jq --raw-output "($how_it_ended) + \", \" + (.messages[-1].text | ascii_downcase | contains(\"teal\") | tostring)" <<<"$job")"
}

run_several_jobs
