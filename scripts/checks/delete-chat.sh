run_delete_chat() {
  local id number note
  if [[ -z "$real_key" ]]; then
    return
  fi
  id=$(start_job "Run the command: echo quince > jam.txt. Then tell me you are done.")
  wait_for_job "$id"
  number=$(private_number "$id")
  same "the chat to delete has a folder" found \
    "$(if docker exec jamjar-sandbox ls /jobs | grep --quiet --line-regexp "$number"; then echo found; else echo gone; fi)"
  note=$(api POST /notes --data '{"text":"The kitchen is green."}' | jq --raw-output '.notes[0].id // .error.message')
  api DELETE "/jobs/$id" >/dev/null
  same "a deleted chat is gone" job_not_found "$(api GET "/jobs/$id" | jq --raw-output '.error.code // "still there"')"
  for _ in $(seq 1 20); do
    if ! docker exec jamjar-sandbox ls /jobs | grep --quiet --line-regexp "$number"; then
      break
    fi
    sleep 0.5
  done
  same "its folder is gone" gone \
    "$(if docker exec jamjar-sandbox ls /jobs | grep --quiet --line-regexp "$number"; then echo found; else echo gone; fi)"
  same "memory stays" "The kitchen is green." "$(api GET /notes | jq --raw-output --argjson id "$note" '.notes[] | select(.id == $id) | .text')"
  api DELETE "/notes/$note" >/dev/null
}

run_delete_chat
