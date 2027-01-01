# Milestones

Source: DECISIONS.md, D1 to D62
Status: Draft, not confirmed

## Order
- Wave 1: M1
- Wave 2: M2, M3, M4, M5
- Joins: M2 and M3 meet in the agent loop and the settings screen. Merge M2 first, then M3, and run both exit checks. M4 and M5 touch neither.
- Shared files in wave 2: M2, M3 and M4 each add screens, M2, M3 and M5 each add to the stack check, and M2, M3 and M4 each add numbered SQL files. M1 gives every screen its own folder and arranges the stack check so each milestone adds its checks in a file of its own. Numbered SQL file names are handed out when a milestone starts.

A milestone can start once every milestone it depends on is done. Milestones in the same wave do not depend on each other.

## M1 Core running end to end
- Goal: The signed-in owner starts a job in the page, the agent runs one command in the sandbox, and the command's output arrives live in the page.
- Depends on: none
- Exit check: `scripts/stack-check.sh` passes on GitHub: after `docker compose up` it signs in, starts a job that asks for a sandbox command, reads that command's output from the live channel, and confirms the sandbox reaches neither the internet nor any core port.
- Status: Not started
- Placed by: user

### Work
- [ ] Setup command that writes the .env settings file with fresh keys and the public address (D49, D24, D55) [blocked: the form of the setup command]
- [ ] Sign-in on the server: the first visitor sets the owner's password, 24-hour session records, the guess counter, the cross-site check and a guard on every address except health and sign-in (D1, D6, D10, D29, D33, D56, D58, D59, D61, D62)
- [ ] Page shell built into the server program, with a password screen and the page checks on GitHub (D4, D12, D45) [blocked: the page's build, test and lint tools]
- [ ] Live channel: a WebSocket from the core to the page, behind sign-in, with origin checks (D7, D38) [blocked: the shape of live messages]
- [ ] Sandbox container: Ubuntu image with the helper listening on a private network with no internet, a user and folder per job, locked down (D2, D9, D15, D16, D22, D42, D50) [blocked: the sandbox's limits and the rights the helper keeps]
- [ ] Link: the core connects to the helper, every command carries the shared key, and one command runs as a job's user (D15, D22, D23) [blocked: the message format between core and helper]
- [ ] Model access through Bifrost with the provider key from the settings file (D8, D24) [blocked: which provider and model come first, and where the job's model is named]
- [ ] Jobs: the conversation and status tables, and the addresses to start a job and read it (D26)
- [ ] Agent loop in the core, one independent loop per job, with one tool: run a command in the sandbox (D3, D51)
- [ ] Job screen in the page: start a job and watch its messages arrive live (D26, D7)
- [ ] End-to-end check added to the stack check (D45, D53) [blocked: how the check reaches a model on GitHub]

### Tracks
- First, alone: merge the skeleton (pull request 2). Then the setup command, the sandbox service and private network in `docker-compose.yml`, and the agreed contracts: the core-to-helper message format, the job addresses beside the sign-in ones of D62, and the shape of live messages. Each track is given its numbered SQL file names here so they cannot collide. The page gets one folder per screen and the stack check one file per milestone, so wave 2 shares neither.
- Track A: the core. Sign-in, jobs, model access and the agent loop, in that order. Owns `cmd/jamjar-core/` and the core's packages under `internal/`.
- Track B: the sandbox. Image, helper and job users. Owns `cmd/jamjar-sandboxd/`, the sandbox's file under `docker/` and the helper's package under `internal/`.
- Track C: the page. Shell, password screen, job screen and the live channel's page side. Owns `ui/`.
- Join: merge B, then A, then C. Run the checks after each; the exit check passes only after C.

## M2 Outside access through the gate
- Goal: A job reaches the web only through an MCP server the classifier allowed, and a call that does not fit the owner's request stalls the job for the owner.
- Depends on: M1
- Exit check: `scripts/stack-check.sh` passes: a job's fitting MCP call is allowed and answered, an unfitting call is refused twice and the job waits for the owner, a switched-off server is never called, and the sandbox cannot reach any MCP container.
- Status: Not started
- Placed by: user

### Work
- [ ] MCP client in the agent loop, through the official Go library, with the gate in front of every call (D9, D13, D37)
- [ ] Classifier: a separate model named in the settings file judges each call from the owner's words, the call and the stated reason (D25, D27, D30, D36)
- [ ] Refusals: one guided retry, then the job stalls until the owner allows or denies it in the page (D31)
- [ ] Settings in the database, changed in the page: classifier strictness starting on balanced, and a switch per MCP server (D32, D46, D47)
- [ ] First built-in MCP server in its own locked-down container, reachable only by the core (D14, D50) [blocked: which MCP servers ship first]

### Tracks
- First, alone: the shape of a classifier verdict and of a stalled job, and the MCP service in `docker-compose.yml`.
- Track A: gate, classifier and refusals in the core. Owns their packages under `internal/`.
- Track B: the MCP server's container. Owns its file under `docker/`.
- Track C: settings screen and the allow or deny prompt. Owns their folders under `ui/`.
- Join: merge B, then A, then C. Run the exit check after each.

## M3 Jobs in full
- Goal: Three jobs work at once while a fourth queues, and the owner redirects a working job, marks it done and finds it again in a list.
- Depends on: M1
- Exit check: `scripts/stack-check.sh` passes: of four jobs started together three run and one queues until a slot frees, a message sent to a working job changes its next step, and a job marked done shows as done in the list.
- Status: Not started
- Placed by: user

### Work
- [ ] Limit on jobs running at once, starting at three, with a queue, changeable in the page (D51, D47)
- [ ] Steering: the owner adds to a working job, and the owner or the agent sets its status (D26)
- [ ] Job list in the page, and a live stream that resumes after a reconnect (D26, D7)

### Tracks
- Tracks: one track. All three pieces change the agent loop and the job screen.

## M4 Sign-in in full
- Goal: The owner signs in with a passkey and ends another device's session from the page.
- Depends on: M1
- Exit check: `go test -race -count=1 ./...` and the page checks pass, and a browser test registers a passkey in a real browser, signs in with it, and ends a second session whose next request is then refused.
- Status: Not started
- Placed by: user

### Work
- [ ] Passkey registration and sign-in: the server addresses with go-webauthn and the page's screens, built together and tried in a real browser (D10, D39, D55, D60) [blocked: whether a passkey alone signs the owner in, and the tool that drives a real browser in checks]
- [ ] Signed-in devices screen in the page, with a way to end each one (D29, D61)
- [ ] Notes in the README on putting a proxy or VPN in front, which passkeys away from localhost need (D28)

### Tracks
- First, alone: the passkey and device addresses, in the form of D57 and D62.
- Track A: server. Owns the sign-in package under `internal/`.
- Track B: page. Owns the sign-in folder under `ui/`.
- Join: merge A, then B. Run the exit check after each.

## M5 Everyday sandbox software
- Goal: A job can use Python with its data and document libraries, Node, git, and the PDF, image and archive tools, with no internet.
- Depends on: M1
- Exit check: `scripts/stack-check.sh` passes: it runs one command per tool on the agreed list inside the sandbox as a job's user, and each answers.
- Status: Not started
- Placed by: user

### Work
- [ ] The everyday set baked into the sandbox image, with no compilers (D43, D16, D42) [blocked: the exact package list]

### Tracks
- Tracks: one track. A single piece, and the only work in this wave that changes the sandbox image.

## Throughout
- D18 Every change reaches main through a pull request the owner merges.
- D20 Go tests use the built-in runner with testify's check helpers: set up in the skeleton.
- D21 One Go module at the root, laid out as recorded.
- D24 Secrets live only in the .env settings file: set up in M1.
- D34 Database changes are numbered SQL files: set up in the skeleton.
- D35 Go's built-in router: set up in the skeleton.
- D36 Everyday, non-private use: the classifier is a reasonable check, not a vault.
- D44, D45 Checks run on pull requests in parallel; the stack check runs when container or security files change. Page checks join in M1.
- D48 Go's built-in structured logger in both programs.
- D50 Every container is locked down in Compose.
- D57 JSON addresses sit under /api with no version, and errors carry a code.

## Already in place
Shown by the passing format, vet, test and stack checks on pull request 2, which waits for the owner's merge.
- D5, D11, D34 One SQLite file through modernc.org/sqlite, with numbered SQL files applied at start.
- D35, D48, D52, D54 The jamjar-core program with its health address, router and logger.
- D28, D41, D50, D53 The core's locked-down distroless container, published on loopback only.
- D20, D40, D44, D45 Go 1.27, testify, and the Go checks and stack check on GitHub.
- D17 The repository aaronburt/jamjar.

## Waiting on you
- D60 says passkeys are built in the piece that adds the page, and the page shell is in M1. Passkeys sit in M4, after the page exists. Confirm that reading, or move them into M1.
- Pull requests 1 (the record, D18 onward) and 2 (the skeleton) are open and unmerged.
- Gap: the form of the setup command (D49). Blocks the setup command in M1.
- Gap: the page's build, test and lint tools. Blocks the page shell in M1.
- Gap: the shape of live messages on the WebSocket. Blocks the live channel in M1.
- Gap: the sandbox's memory and process limits and the rights the helper keeps (D50). Blocks the sandbox container in M1.
- Gap: the message format between core and helper. Blocks the link in M1.
- Gap: which model provider and model come first, and where the job's model is named. Blocks model access in M1.
- Gap: how the end-to-end check reaches a model on GitHub. Blocks the end-to-end check in M1.
- Gap: which MCP servers ship first. Blocks the first built-in MCP server in M2.
- Gap: whether a passkey alone signs the owner in (D60), and the tool that drives a real browser in checks. Blocks passkeys in M4.
- Gap: the exact sandbox package list (D43). Blocks M5.
