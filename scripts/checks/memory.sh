ask_boat() {
  local id
  id=$(start_job "What is my boat called? Answer with its name only. If you don't know, answer: unknown. Use no tools.")
  wait_for_job "$id"
  jq '[.messages[] | select(.role == "agent") | .text | ascii_downcase | contains("marigold")] | any' <<<"$job"
}

run_memory() {
  local id request note
  if [[ -z "$real_key" ]]; then
    return
  fi
  id=$(start_job "My boat is called Marigold. Suggest that as a note for your memory, so that my other chats know it too.")
  wait_for_job "$id"
  same "a chat that suggests a note finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  request=$(api GET /notes | jq --raw-output --arg id "$id" \
    '[.waiting[] | select(.job_id == $id and .action == "add" and (.text | ascii_downcase | contains("marigold")))][0].id // "none"')
  same "the note waits for the owner" true "$([[ "$request" != none ]] && echo true || echo false)"
  if [[ "$request" == none ]]; then
    return
  fi
  same "another chat doesn't know it yet" false "$(ask_boat)"

  api POST "/note-requests/$request" --data '{"answer":"allowed"}' >/dev/null
  note=$(api GET /notes | jq --raw-output '[.notes[] | select(.text | ascii_downcase | contains("marigold"))][0].id // "none"')
  same "a new chat knows it once approved" true "$(ask_boat)"

  api DELETE "/notes/$note" >/dev/null
  same "a new chat doesn't know it once deleted" false "$(ask_boat)"
}

run_memory
