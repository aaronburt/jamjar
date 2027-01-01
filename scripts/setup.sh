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
for line in JAMJAR_SANDBOX_KEY JAMJAR_SEARXNG_SECRET; do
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
add JAMJAR_SEARXNG_SECRET "$key"
for line in JAMJAR_CLASSIFIER_MODEL ANTHROPIC_API_KEY OPENAI_API_KEY GEMINI_API_KEY OPENCODE_API_KEY OPENROUTER_API_KEY DEEPSEEK_API_KEY MISTRAL_API_KEY GROQ_API_KEY XAI_API_KEY COHERE_API_KEY CEREBRAS_API_KEY FIREWORKS_API_KEY PERPLEXITY_API_KEY NEBIUS_API_KEY PARASAIL_API_KEY HUGGINGFACE_API_KEY BASETEN_API_KEY BYTEPLUS_API_KEY MINIMAX_API_KEY KIMCHI_API_KEY SARVAM_API_KEY WAFER_API_KEY OLLAMA_URL VLLM_URL SGLANG_URL; do
  add "$line" ""
done

echo
echo "Settings are in $(pwd)/$settings. Add a key for at least one model provider, and a model in JAMJAR_CLASSIFIER_MODEL if jobs may use the web, then run: docker compose up --build --detach"
