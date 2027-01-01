run_chat_controls() {
  local added file id other number
  if [[ -z "$real_key" ]]; then
    return
  fi
  added=$(printf 'The word is marmalade.\n' | api POST '/uploads?name=note.txt' --data-binary @-)
  file=$(jq --raw-output '.file.id // .error.message' <<<"$added")
  same "a file is added" "note.txt 23 false" "$(jq --raw-output '.file | "\(.name) \(.size) \(.added)"' <<<"$added")"
  id=$(jq --null-input --arg file "$file" '{message: "Which word does the file I added name? Reply with that word and nothing else.", files: [$file]}' |
    api POST /jobs --data @- | jq --raw-output '.job.id // .error.message')
  wait_for_job "$id"
  same "a chat with an added file finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "the file is in the chat's uploads folder" $'The word is marmalade.\n{"exit_code":0}' \
    "$(as_job "$(private_number "$id")" 'cat uploads/note.txt')"
  same "its reply names the word in the file" true \
    "$(jq '.messages[-1].text | ascii_downcase | contains("marmalade")' <<<"$job")"

  other=$(api GET "/providers/${real_model%%/*}/models" |
    jq --raw-output '[.models[]? | select(startswith("glm-"))] | sort | last // empty')
  same "another maker's model is listed to change to" found "$(if [[ -n "$other" ]]; then echo found; else echo none; fi)"
  other="${real_model%%/*}/$other"
  id=$(jq --null-input --arg model "$other" '{message: "Run the command: echo plum > jam.txt. Then tell me you are done.", model: $model}' |
    api POST /jobs --data @- | jq --raw-output '.job.id // .error.message')
  wait_for_job "$id"
  same "a chat runs on a model chosen for it" "$other done" "$(jq --raw-output ".job.model + \" \" + ($how_it_ended)" <<<"$job")"
  same "its model can be changed" "$real_model" \
    "$(api PUT "/jobs/$id" --data "{\"model\":\"$real_model\"}" | jq --raw-output '.job.model // .error.message')"
  same "the default model stays as it was" "$real_model" "$(api GET /settings | jq --raw-output .settings.default_model)"
  api POST "/jobs/$id/messages" --data '{"message":"Read jam.txt with a command and tell me the word in it."}' >/dev/null
  wait_for_job "$id"
  same "the new model carries the chat on" "done, true" \
    "$(jq --raw-output "($how_it_ended) + \", \" + (.messages[-1].text | ascii_downcase | contains(\"plum\") | tostring)" <<<"$job")"

  id=$(api POST /jobs --data '{"message":"Search the web for the words plum jam.","safety_check":false}' | jq --raw-output '.job.id // .error.message')
  wait_for_job "$id"
  same "with the safety check off a web call waits for its owner" "waiting, unchecked and waiting" \
    "$(jq --raw-output ".job.status + \", \" + ($verdicts)" <<<"$job")"
  number=$(jq '.checks[-1].id' <<<"$job")
  same "the owner can allow it" queued \
    "$(api POST "/jobs/$id/checks/$number" --data '{"answer":"allowed"}' | jq --raw-output '.job.status // .error.message')"
  api POST "/jobs/$id/stop" >/dev/null
}

run_chat_controls
