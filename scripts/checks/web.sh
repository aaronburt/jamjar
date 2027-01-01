expect jamjar-web "memory limit" '{{.HostConfig.Memory}}' 268435456
expect jamjar-web "process limit" '{{.HostConfig.PidsLimit}}' 128
expect jamjar-web "no published port" "$ports" ''
expect jamjar-web "unprivileged user" '{{.Config.User}}' 65532
expect jamjar-browser "memory limit" '{{.HostConfig.Memory}}' 1073741824
expect jamjar-browser "processor limit" '{{.HostConfig.NanoCpus}}' 2000000000
expect jamjar-browser "process limit" '{{.HostConfig.PidsLimit}}' 512
expect jamjar-browser "no published port" "$ports" ''
expect jamjar-browser "unprivileged user" '{{.Config.User}}' 65532:65532
expect jamjar-browser "networks" '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}' 'jamjar_browser '
expect jamjar-searxng "memory limit" '{{.HostConfig.Memory}}' 536870912
expect jamjar-searxng "process limit" '{{.HostConfig.PidsLimit}}' 128
expect jamjar-searxng "no published port" "$ports" ''
expect jamjar-searxng "unprivileged user" '{{.Config.User}}' 65532:65532
expect jamjar-searxng "networks" '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}' 'jamjar_search '

members() {
  docker network inspect --format '{{range .Containers}}{{println .Name}}{{end}}' "$1" | sed '/^$/d' | sort
}

same "only the core and the web server are on the tools network" $'jamjar-core\njamjar-web' "$(members jamjar_web)"
same "only the web server and the browser are on the browser network" $'jamjar-browser\njamjar-web' "$(members jamjar_browser)"
same "only the web server and SearXNG are on the search network" $'jamjar-searxng\njamjar-web' "$(members jamjar_search)"

web_tool() {
  local request
  request=$(jq --null-input --compact-output --arg name "$1" --argjson arguments "$2" \
    '{jsonrpc: "2.0", id: 1, method: "tools/call", params: {name: $name, arguments: $arguments, _meta: {"jamjar/limits": {results: 10, seconds: 30, characters: 24000}}}}')
  docker run --rm --network jamjar_web --entrypoint /bin/bash "$image" -c '
    exec 3<>/dev/tcp/jamjar-web-tools/8082
    printf "POST / HTTP/1.0\r\nHost: jamjar-web-tools\r\nContent-Type: application/json\r\nAccept: application/json, text/event-stream\r\nContent-Length: %s\r\n\r\n%s" "${#1}" "$1" >&3
    cat <&3' bash "$request" | tr --delete '\r' | sed '1,/^$/d' | jq --raw-output '.result.content[0].text // .error.message'
}

read_page() {
  web_tool read_page "$(jq --null-input --arg address "$1" '{address: $address}')"
}

for _ in $(seq 1 20); do
  example=$(read_page https://example.com/ || true)
  if grep --quiet "Example Domain" <<<"$example"; then
    break
  fi
  sleep 1
done
same "a public page is read in the browser" "Title: Example Domain" "$(head --lines 1 <<<"$example")"

for address in "http://$server_address:$server_service_port/" "http://jamjar-searxng:8080/" "http://jamjar-web-tools:8082/" \
  "http://jamjar-web-guard:8083/" "http://localhost:9223/json/version" "http://169.254.169.254/"; do
  same "the browser cannot open $address" "JamJar could not open this address." "$(read_page "$address" | sed --quiet 5p)"
done

from_browser() {
  docker exec jamjar-browser timeout 5 bash -c "if : </dev/tcp/$1/$2; then echo reached; else echo blocked; fi" 2>/dev/null || echo blocked
}

same "the browser's container reaches the guard, so the probe works" reached "$(from_browser jamjar-web-guard 8083)"
same "the browser's container cannot reach the internet by itself" blocked "$(from_browser 1.1.1.1 443)"
same "the browser's container cannot reach the server" blocked "$(from_browser "$server_address" "$server_service_port")"
same "the browser's container finds no tools port" blocked "$(from_browser jamjar-web-guard 8082)"
address_on() {
  docker inspect --format "{{.NetworkSettings.Networks.$2.IPAddress}}" "$1"
}

same "the sandbox cannot reach the web server" blocked "$(reach "$(address_on jamjar-web jamjar_web)" 8082)"
same "the sandbox cannot reach the browser" blocked "$(reach "$(address_on jamjar-browser jamjar_browser)" 9222)"
same "the sandbox cannot reach SearXNG" blocked "$(reach "$(address_on jamjar-searxng jamjar_search)" 8080)"

found=$(web_tool web_search '{"words": "strawberry jam recipe"}')
if [[ "$found" == "1. "* || "$found" == "no search engine answered"* ]]; then
  echo "ok   SearXNG answers a search: $(head --lines 2 <<<"$found" | paste --serial --delimiters ' ')"
else
  same "SearXNG answers a search" "results, or which engines did not answer" "$found"
fi

docker stats --no-stream --format 'memory in use: {{.Name}} {{.MemUsage}}'
