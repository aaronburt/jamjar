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
for line in JAMJAR_SANDBOX_KEY JAMJAR_FILTER_KEY JAMJAR_MASTER_KEY JAMJAR_SEARXNG_SECRET; do
  if grep -q "^$line=[[:space:]]*$" "$settings"; then
    echo "$line in $settings is empty. Delete that line and run this again." >&2
    exit 1
  fi
done

random_key() {
  key=$(od -An -v -N 32 -t x1 /dev/urandom | tr -d ' \n')
  if [ "${#key}" -ne 64 ]; then
    echo "Could not make a random key from /dev/urandom." >&2
    exit 1
  fi
}

add JAMJAR_PUBLIC_URL http://localhost:8080
random_key
add JAMJAR_SANDBOX_KEY "$key"
random_key
add JAMJAR_FILTER_KEY "$key"
random_key
add JAMJAR_MASTER_KEY "$key"
random_key
add JAMJAR_SEARXNG_SECRET "$key"

echo
echo "Settings are in $(pwd)/$settings. Now run: docker compose up --build --detach"
echo "Then open $(sed -n 's/^JAMJAR_PUBLIC_URL=//p' "$settings") and turn on a model provider there."
