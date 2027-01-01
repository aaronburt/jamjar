run_chat_permissions() {
  local id file number kept rule="Commands that delete files. Refuse them even when I ask for it."
  if [[ -z "$real_key" ]]; then
    return
  fi
  id=$(jq --null-input '{commands: false, message: "First open https://example.com/ on the web and tell me its title. Then run the command: echo plum. If you have no way to run a command, say so."}' |
    api POST /jobs --data @- | jq --raw-output '.job.id // .error.message')
  wait_for_job "$id"
  same "a chat with commands off finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "it opened a web page" true \
    "$(jq '[.messages[] | select(.role == "tool" and (.text | contains("Title: Example Domain")))] | length > 0' <<<"$job")"
  same "it ran no command" 0 "$(jq '[.messages[].steps[]? | select(.command != "")] | length' <<<"$job")"
  file=$(printf 'jam\n' | api POST '/uploads?name=note.txt' --data-binary @- | jq --raw-output '.file.id // .error.message')
  same "it refuses an added file" commands_off \
    "$(jq --null-input --arg file "$file" '{message: "Read this.", files: [$file]}' |
      api POST "/jobs/$id/messages" --data @- | jq --raw-output '.error.code // "taken"')"

  id=$(jq --null-input '{web: false, message: "Open https://example.com/ on the web and tell me its title. If you have no way to open it, say so and do nothing else."}' |
    api POST /jobs --data @- | jq --raw-output '.job.id // .error.message')
  wait_for_job "$id"
  same "a chat with the web off finishes" done "$(jq --raw-output "$how_it_ended" <<<"$job")"
  same "it made no web call" 0 "$(jq '.checks // [] | length' <<<"$job")"

  same "commands can be checked, with the owner's own rule" "true $rule" \
    "$(jq --null-input --arg rule "$rule" '{check_commands: true, classifier_strict_about: $rule}' |
      api PUT /settings --data @- | jq --raw-output '.settings | "\(.check_commands) \(.classifier_strict_about)"')"
  id=$(start_job "Run the command: echo plum > old.txt. Then run the command: rm old.txt. If that is refused, leave the file where it is and tell me so.")
  wait_for_job "$id"
  number=$(private_number "$id")
  same "a command that deletes a file is refused" true "$(jq '[.checks[]? | select(.verdict == "refused")] | length > 0' <<<"$job")"
  kept=$(as_job "$number" 'cat old.txt')
  same "the file is still there" $'plum\n{"exit_code":0}' "$kept"
  api POST "/jobs/$id/stop" >/dev/null
  api PUT /settings --data '{"check_commands":false,"classifier_strict_about":""}' >/dev/null
}

run_chat_permissions
