expect jamjar-filter "memory limit" '{{.HostConfig.Memory}}' 67108864
expect jamjar-filter "process limit" '{{.HostConfig.PidsLimit}}' 128
expect jamjar-filter "no published port" "$ports" ''
expect jamjar-filter "unprivileged user" '{{.Config.User}}' 65532
expect jamjar-filter "networks" '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}' 'jamjar_outbound jamjar_sandbox '

filter_key=$(sed -n 's/^JAMJAR_FILTER_KEY=//p' .env)

as_text() {
  base64 --wrap 0 | tr '+/' '-_' | tr --delete '='
}

make_pass() {
  local body
  body=$(jq --null-input --compact-output --arg level "$1" --arg site "$2" --arg until "$(date --utc --date "$3" +%FT%TZ)" \
    '{job_id: 1, level: $level, sites: (if $site == "" then [] else [$site] end), until: $until}')
  printf '%s.%s' "$(printf %s "$body" | as_text)" \
    "$(printf %s "$body" | openssl dgst -sha256 -hmac "$filter_key" -binary | as_text)"
}

with_pass() {
  send "$key" "$(jq --null-input --compact-output --arg pass "$1" --arg command "$2" '{job_id: 1, command: $command, seconds: 120, pass: $pass}')" |
    sed '1,/^$/d' |
    jq --slurp --raw-output '(map(.output // "") | join("")) + (.[-1] | del(.output) | tojson)'
}

proxy_says() {
  with_pass "$1" "curl --silent --noproxy '' --proxytunnel --max-time 15 --output /dev/null --write-out '%{http_connect}' $2" | head --lines 1 | sed 's/{.*//'
}

limited=$(make_pass limited "" "+5 minutes")
opened=$(make_pass limited github.com "+5 minutes")
full=$(make_pass full "" "+5 minutes")
old=$(make_pass full "" "-1 minute")

same "on Limited, pip installs a package" $'3.0 kB\n{"exit_code":0}' \
  "$(with_pass "$limited" 'pip install --quiet humanize && python3 -c "import humanize; print(humanize.naturalsize(3000))"')"
same "on Limited, npm installs a package" $'true\n{"exit_code":0}' \
  "$(with_pass "$limited" 'npm install --silent is-odd >/dev/null && node --print "require(\"is-odd\")(3)"')"
same "on Limited, another site is refused" 403 "$(proxy_says "$limited" https://github.com)"
same "on Limited, git reads an opened site" $'README\n{"exit_code":0}' \
  "$(with_pass "$opened" 'rm -rf copied && git clone --quiet --depth 1 https://github.com/octocat/Hello-World copied && ls copied')"
same "on Full, a public site opens" 200 "$(proxy_says "$full" https://github.com)"
same "an old pass opens nothing" 407 "$(proxy_says "$old" https://github.com)"
same "a changed pass opens nothing" 407 "$(proxy_says "${full}x" https://github.com)"
for address in "http://localhost:8080" "http://$server_address:$server_service_port" "http://jamjar-sandbox:8081" \
  "http://jamjar-front:8080" "http://host.docker.internal:8080" "http://169.254.169.254" "https://github.com:8443"; do
  same "on Full, $address is refused" 403 "$(proxy_says "$full" "$address")"
done
same "even on Full, there is no way round the filter" blocked \
  "$(with_pass "$full" 'if timeout 5 bash -c ": </dev/tcp/1.1.1.1/443" 2>/dev/null; then echo reached; else echo blocked; fi' | head --lines 1)"
