# JamJar

A self-hosted agent service: start a chat and it does the work in a sandbox. The decisions behind it are in [DECISIONS.md](DECISIONS.md).

So far this is the core program with its database, sign-in with a password or passkeys, chats, access to model providers and the agent loop, and a sandbox where the agent runs commands. Its web page sets the password, starts chats and shows them working.

## Run

JamJar needs Docker Engine 28 or newer. Setup writes the settings file, `.env`, with fresh random keys; running it again keeps what is already there and adds any line that is new. Then start:

```sh
./scripts/setup.sh
docker compose up --build --detach
curl http://127.0.0.1:8080/healthz
```

The health address answers `ok` once the database is open and its numbered SQL files have been applied. Data is kept in the `jamjar_data` volume, with the files you add until their message is sent, and chat files in `jamjar_jobs`.

## Sign-in

Until a password is set, whoever reaches JamJar first sets it, so open <http://localhost:8080> and set yours straight after the first start. The page then asks for a model provider and a model.

A signed-in device stays signed in for 24 hours. Ten wrong passwords in five minutes pause password sign-in for everyone until the five minutes end. These limits, and the shortest password, can be changed in Settings, under Sign-in.

A passkey signs you in with your fingerprint, face or a security key. Add one in Settings, under Sign-in, where you can also change your password and end another device's session. An open page on that device can take up to 30 seconds to notice. A passkey signs in by itself, so JamJar asks for your password before it adds one. The password keeps working beside it.

## Reaching it from other devices

JamJar listens only on the server itself, at `127.0.0.1:8080`, and speaks plain HTTP. To reach it from elsewhere, put a reverse proxy or a VPN that brings its own HTTPS in front of it. Then tell JamJar the new address in `.env` and restart it:

```sh
JAMJAR_PUBLIC_URL=https://jamjar.example.com
```

```sh
docker compose up --detach
```

- With [Caddy](https://caddyserver.com/docs/quick-starts/reverse-proxy), which fetches its own certificate, two lines in the Caddyfile are enough: the address `jamjar.example.com` followed by `reverse_proxy 127.0.0.1:8080`. It has to run on the server itself, not in a container of its own.
- With [Tailscale Serve](https://tailscale.com/docs/reference/tailscale-cli/serve), `tailscale serve --bg 8080` gives your own devices an `https://` address ending in `.ts.net`.
- Any other proxy has to pass WebSocket connections on, or chats will not update live.

Sign-in works only at the address in `JAMJAR_PUBLIC_URL`. Passkeys need that address to be `https://` with a domain name, or localhost; on a bare IP address only the password works. Passkeys belong to the address they were added at, so after changing it, sign in with your password and add them again.

## Models

JamJar reaches model providers through Bifrost. Turn one on in the page: on the first start, then in Settings, under Models. Changes take effect at once, from the next model call.

- With a key: Anthropic, OpenAI, Google Gemini, OpenCode Go, OpenRouter, DeepSeek, Mistral, Groq, xAI, Cohere, Cerebras, Fireworks, Perplexity, Nebius, Parasail, Hugging Face, Baseten, BytePlus, MiniMax, Kimchi, Sarvam and Wafer.
- With the address of a model server on your own machines: Ollama, vLLM and SGLang. The address starts with `http://` or `https://`.

Inside JamJar the name `host.docker.internal` points at the server itself, so Ollama on the same machine is `http://host.docker.internal:11434`. The model server has to listen on an address Docker can reach, not only on 127.0.0.1. Only these three providers may call addresses on a private network.

Keys are stored in the database, encrypted with AES-256-GCM under a key derived from `JAMJAR_MASTER_KEY` in `.env`, and the page never shows one again. Back up `.env` with the database, and keep the two copies apart: together they give the keys away. If the master key is lost or changed, JamJar still starts, and Settings marks each provider whose key has to be saved again. Provider keys and addresses written in `.env` are not read.

Only OpenCode Go is checked against the real service. The others rest on Bifrost and on tests against a stand-in server. A model that cannot use tools fails its chat with the provider's own message.

Most of JamJar's starting values and limits can be changed in Settings. The ones you rarely need are folded under More at the end of each section, and an arrow beside a changed value puts the starting one back. The limits that keep JamJar safe, such as chats never reaching your home network, can't be changed.

You can give JamJar and its agent names of their own in Settings, under Appearance. They start as JamJar and Jammy. The page's title uses the first, and chats use the second. The logo can be changed there too: pick a PNG, JPEG or WebP picture. Your browser shrinks it to fit 256 by 256 pixels before it is sent. The sign-in page always shows the jar.

JamJar also asks for your name before your first chat. It shows beside Settings, where you can change it by pressing it, and it is sent to a chat's model with every call.

Chats run on one default model, named as provider/model, such as `opencode-go/deepseek-v4.1-flash` or `ollama/qwen3`, and chosen in the page: on the first start, then in Settings, under Models. Pick a provider that is turned on, then one of its models. Where a provider gives no list, type the model's name. A chat cannot be started until it is set.

The model at the top right of a chat changes the model of that chat alone, from its next step on. The new model reads the whole chat again, along with the thinking saved from the old one. On the start page the same button sets the model for the chat you are about to start.

Under the model is a choice named Thinking, for models that let you set how hard they think. It offers the levels that model takes, starts on the model's own default, and has its own setting for each chat, new chats, the safety check, chat titles and the home page heading. A model that is known to think, but without known levels, offers low, medium and high, and its provider may refuse one. For the safety check, titles and heading, a high level can use up the small room they have for an answer.

The levels come from a list inside JamJar, `internal/thinking/list.json`, taken from Bifrost's public one. To renew it, run the workflow named thinking-levels by hand under Actions on GitHub. It checks the new list, puts it with its hash on a branch, and links to the pull request for you to review and merge. JamJar checks the hash when it is built and when it starts, and never contacts Bifrost's site itself. `go run ./cmd/thinking-list` does the same renewal on your own machine.

When a model thinks before it answers, its thinking is stored with the reply and sent back on the chat's later calls. The addresses below do not return it.

Up to three chats run at once and the rest wait their turn. A run pauses after 50 model calls until you reply to the chat. Both numbers are in Settings, under Chats: 1 to 10 chats, and 10 to 500 model calls. Chats that were running when JamJar stopped carry on when it starts again.

A chat starts out named after the first line of your message. Choose a model for Chat titles in Settings, under Models, and JamJar keeps the names fitting: when it starts and every 30 minutes after, that model reads the first and newest messages of each chat that has something new and is not working. The switch for this is Automatic summaries, under Chats.

The same model writes a one-sentence summary of each chat. Choose a model for Home page heading, under Models, and it uses those titles and summaries, with your name and the part of the day, to write the heading on the home page. It never gets your messages. A new heading is written at 05:00, 12:00, 17:00 and 22:00, when JamJar starts, and when you change its model, your name or its times so that another part of the day applies. Its switch, those times, the number of chats it sees and your time zone are in Settings, under Appearance. The plain heading shows whenever there is no suggested one.

A message to a working chat lets the running step finish, drops the steps planned after it, and is read before anything else. When the agent cannot go on without you, it asks with its `ask_owner` tool and the chat waits for your reply. Any chat that is not queued can be marked as done, which stops it first if it is working, and a new message continues it.

## Memory, instructions and search

Memory is a list of short notes that every chat is given. Read, add, edit and delete them in Settings, under Memory. A chat can suggest a note, a change to one or its removal, and nothing counts until you approve it, in the chat or under Memory. A note holds up to 500 characters and all of them together 8 KB. Notes are sent to a chat's model with every call, unless you switch memory off with the brain button at the top of that chat.

What JamJar tells every model about how to work is in Settings, under Instructions. You can rewrite it, up to 4,000 characters, and put the built-in text back. Chats follow the new text from their next step. The safety check reads neither your notes nor these instructions.

"Delete this chat", in the menu at the top of a chat, removes it with its messages and files, and stops it first if it is working. This can't be undone. Notes it added to memory stay, and so do its suggestions that still wait for your answer. Backups you made of the volumes still hold the chat.

The magnifying glass above your chats searches their titles, your messages and JamJar's replies, and opens a chat at the message it found.

## Live updates

A signed-in page follows every chat over one WebSocket at `/api/live`. It carries each chat and message in the same JSON as the chat addresses, which still say `job`, and the text of a reply or a command's output while it is still being written. The channel only sends; starting, answering and stopping a chat stay ordinary requests.

## Sandbox

The agent's commands go through its `run_command` tool. Each command runs in the sandbox container as its chat's own user, in the chat's own folder, for at most 120 seconds (changed in Settings, under Chats), and everything it started is stopped when it ends. The sandbox can reach neither the core nor your server.

It comes with Python and its everyday data and document libraries, Node, git, curl, and tools for PDFs, images and archives. What commands can reach on the internet is set per chat, behind the shield at the top:

- **Offline**: nothing.
- **Limited**: PyPI and npm, so that pip and npm can install packages. When a command needs another website, the agent asks to open it with its `open_site` tool, and the safety check decides. The shield lists the sites a chat has opened, and changing the level closes them. While Web is off for the chat, or for every chat in Settings, no site can be opened and the opened ones are closed until it is on again. New chats start here, which you can change in Settings, under Chats.
- **Full**: any public website. Each command is judged by the safety check first, even while "Check commands too" is off.

The sandbox has no connection of its own. Programs go online through `jamjar-filter`, a small container that holds each chat to its level. On every level it refuses your home network, JamJar's own containers and JamJar's own page, and any port other than 80 and 443. A program that ignores the usual proxy settings stays offline. With the safety check off in a chat, its commands run unchecked and you answer each request for a website yourself.

All chats share the sandbox's 2 GB of memory, two processors and 512 processes. Chat folders have no size limit of their own, and packages a chat installs are kept in its folder.

Files you add with the paperclip go into a folder named `uploads` inside the chat's folder, where its commands can read and change them. A file can be up to 100 MB, and a message can have 20; both can be changed in Settings, under Chats. JamJar holds a file until you send the message, and deletes one that was never sent after a day. Chats read PDFs with the sandbox's own tools.

## Web access

The agent has no internet connection of its own. Apart from what commands may reach in the sandbox, it reaches the web only by asking the core for a search or a page, and the core puts every one of those calls to a second model, the classifier, before it goes out. The classifier sees your messages in the chat, the call, and the agent's reason for it, and answers whether the call fits what you asked for.

To switch web access on, choose the model for the safety check in Settings, under Models. Without one, only chats with the safety check off can use the web.

- A refused call is not sent. The agent is told in one sentence what would fit and may try again.
- If its next web call is refused too, or the classifier gives no usable answer twice, the chat waits for you to allow or deny that one call.
- The shield at the top of a chat holds its switches for the web, the safety check and commands. A chat is never given a tool that is switched off for it, and only you can switch it back on.
- A chat with commands off may browse any topic, and the classifier then only looks for private details leaving, and for anything you told it to be strict about. Such a chat takes no files.
- With the safety check off in a chat, every web call in it waits for you to allow or deny it, and no classifier is needed.
- Settings has an off switch for web access under Chats. Under Safety check you choose how strict the classifier is (lenient, balanced or strict), and tell it in your own words what to be relaxed or strict about. Strict wins over relaxed, and the rule against sending out private details always stays.
- Commands are not checked unless you switch on "Check commands too" there, or the chat's internet is on Full. Each command then costs one more model call.

Three containers do the work:

- `jamjar-web` is JamJar's own MCP server with two tools, `web_search` and `read_page`. Only the core can reach it.
- `jamjar-browser` is Chrome without a window. It has no internet connection of its own: everything a page loads goes through a guard in `jamjar-web`, which refuses any address that is not on the public internet. Each page opens in a fresh session.
- `jamjar-searxng` is [SearXNG](https://docs.searxng.org), which passes searches on to public search engines. Those engines see the search words and your server's address. SearXNG is licensed under the AGPL and runs unchanged.

A page has 30 seconds to load, and one page opens at a time. PDFs, downloads and pages behind a sign-in cannot be read.

## Test

```sh
gofmt -l cmd internal
go vet ./...
go test -race -count=1 ./...
go test -race -count=1 -exec sudo ./internal/sandboxd
```

Page reading is tested in a real browser when `JAMJAR_CHROMIUM` names a Chromium program, and skipped otherwise.

The last line runs the sandbox helper's tests as root, because they switch between chat users; without root they are skipped.

The page is in `ui` and needs Node 26. Its browser tests start the real core with a throwaway database, so they need Go too:

```sh
cd ui
npm ci
npm run format:check
npm run lint
npm run typecheck
npm test
npx playwright install chromium
npm run test:browser
```

To check the running containers, their lock-down settings, what the sandbox can reach, and run one real chat on OpenCode Go (needs Docker, `jq`, a fresh install with no password set yet and a key in the shell variable `OPENCODE_API_KEY`, and writes `.env` if it is missing):

```sh
scripts/stack-check.sh
```
