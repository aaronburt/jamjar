#!/bin/sh
set -eu
umask 077
cd "$(dirname "$0")/.."

settings=.env

add() {
  if grep -q "^$1=" "$settings"; then
    echo "kept   $1"
  else
    printf '%s=%s\n' "$1" "$2" >>"$settings"
    echo "wrote  $1"
  fi
}

touch "$settings"
chmod 600 "$settings"
if [ -n "$(tail -c 1 "$settings")" ]; then
  echo >>"$settings"
fi
if grep -q '^JAMJAR_SANDBOX_KEY=[[:space:]]*$' "$settings"; then
  echo "JAMJAR_SANDBOX_KEY in $settings is empty. Delete that line and run this again." >&2
  exit 1
fi

key=$(od -An -v -N 32 -t x1 /dev/urandom | tr -d ' \n')
if [ "${#key}" -ne 64 ]; then
  echo "Could not make a random key from /dev/urandom." >&2
  exit 1
fi

add JAMJAR_PUBLIC_URL http://localhost:8080
add JAMJAR_SANDBOX_KEY "$key"
add ANTHROPIC_API_KEY ""
add OPENAI_API_KEY ""
add GEMINI_API_KEY ""
add OPENCODE_API_KEY ""

echo
echo "Settings are in $(pwd)/$settings. Add a key for at least one model provider, then run: docker compose up --build --detach"
