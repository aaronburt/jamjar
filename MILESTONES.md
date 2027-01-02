# Milestones

Source: DECISIONS.md, D1 to D62
Status: Confirmed 2027-01-01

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
- Status: Done
- Placed by: user

### Work
- [x] Setup command that writes the .env settings file with fresh keys and the public address (D49, D55, D87, D148, D151)
- [x] Sign-in on the server: the first visitor sets the owner's password, 24-hour session records, the guess counter, the cross-site check and a guard on every address except health and sign-in (D1, D6, D10, D29, D33, D56, D58, D59, D61, D62)
- [x] Page shell built into the server program, with a password screen and the page checks on GitHub (D4, D12, D45, D103 to D108, D111)
- [x] Live channel: a WebSocket from the core to the page, behind sign-in, with origin checks (D7, D38, D93, D101)
- [x] Sandbox container: Ubuntu image with the helper listening on a private network with no internet, a user and folder per job, locked down (D2, D9, D15, D16, D22, D42, D50, D88, D91)
- [x] Link: the core connects to the helper, every command carries the shared key, and one command runs as a job's user (D15, D22, D23, D86, D89, D90)
- [x] Model access through Bifrost with provider keys set in the page and stored encrypted, including OpenCode Go, the approved provider list and stored thinking (D8, D147 to D152, D71 to D73, D95, D96, D102, D114, D115)
- [x] Jobs: the conversation and status tables, and the addresses to start a job and read it (D26)
- [x] Agent loop in the core, one independent loop per job, with one tool: run a command in the sandbox (D3, D51, D76 to D85, D90)
- [x] Job screen in the page: start a job and watch its messages arrive live (D26, D7, D109, D116, D118, D120, D121)
- [x] End-to-end check added to the stack check (D45, D53, D92, D94)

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
- Status: Done
- Placed by: user

### Work
- [x] MCP client in the agent loop, through the official Go library, with the gate in front of every call (D9, D13, D37, D135)
- [x] Classifier: a separate model chosen in the page judges each call from the owner's words, the call and the stated reason (D25, D27, D30, D36, D129, D135)
- [x] Refusals: one guided retry, then the job stalls until the owner allows or denies it in the page (D31)
- [x] Settings in the database, changed in the page: classifier strictness starting on balanced, and a switch per MCP server (D32, D46, D47)
- [x] First built-in MCP server in its own locked-down container, reachable only by the core (D14, D50, D125 to D134)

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
- Status: Done
- Placed by: user

### Work
- [x] Limit on jobs running at once, starting at three, with a queue, changeable in the page (D51, D47, D145)
- [x] Steering: the owner adds to a working job, and the owner or the agent sets its status (D26, D143, D144, D146)
- [x] Job list in the page, and a live stream that resumes after a reconnect (D26, D7, D145)

### Tracks
- Tracks: one track. All three pieces change the agent loop and the job screen.

## M4 Sign-in in full
- Goal: The owner signs in with a passkey and ends another device's session from the page.
- Depends on: M1
- Exit check: `go test -race -count=1 ./...` and the page checks pass, and a browser test registers a passkey in a real browser, signs in with it, and ends a second session whose next request is then refused.
- Status: Not started
- Placed by: user

### Work
- [x] Passkey registration and sign-in: the server addresses with go-webauthn and the page's screens, built together and tried in a real browser (D10, D39, D55, D60, D154, D155, D156)
- [x] Signed-in devices screen in the page, with a way to end each one (D29, D61, D156)

D60 says passkeys are built in the piece that adds the page. The owner confirmed on 2027-01-01 that they stay here: after the page of M1 exists, and tried in a real browser.
- [x] Notes in the README on putting a proxy or VPN in front, which passkeys away from localhost need (D28)

### Tracks
- First, alone: the passkey and device addresses, in the form of D57 and D62.
- Track A: server. Owns the sign-in package under `internal/`.
- Track B: page. Owns the sign-in folder under `ui/`.
- Join: merge A, then B. Run the exit check after each.

## Chat permissions
- Goal: A chat can be limited, such as a research chat that can use the web but not run code.
- Depends on: M2. Built before M5 by the owner's choice (D191).
- Exit check: `scripts/stack-check.sh` passes on GitHub: a chat with commands off is never given the command tool and refuses an added file, and it can open a web page that has nothing to do with its request; a chat with the web off is never given the web tools; and with command checking on and "Be strict about" saying not to delete files, a command that deletes a file is refused.
- Status: In progress
- Placed by: user

### Work
- [x] Web and commands switches on each chat, behind the shield (D184, D185, D186, D189, D190, D209)
- [x] A chat that can't run commands browses any topic, checked for leaks, and takes no files (D187, D188)
- [x] The safety check menu in Settings: the owner's own instructions and the switch for judging commands (D192 to D196, D199, D215). Settings split into sections comes first (D206, D207, D208).

## M7 Memory, own instructions and search
- Goal: What the owner approves once is known in every chat, the model follows the owner's own instructions, and any old chat can be found by its words.
- Depends on: M3. Built before M5 and M6 by the owner's choice (D219).
- Exit check: `scripts/stack-check.sh` passes: a note suggested in one chat is absent from another until approved, present after, and gone once deleted. The Go tests and the page checks for instructions and search pass.
- Status: In progress
- Placed by: user

### Work
- [x] One shared memory in the database, given to the model in every chat (D177)
- [x] Notes suggested by the agent wait for the owner's yes while the chat carries on (D174)
- [x] A Memory section in Settings to read, add, edit and delete notes, with the smaller rules: size limits, where a note came from, what happens when it is full (D179)
- [x] A memory switch on each chat (D185, D189)
- [x] The owner's own instructions, in place of the built-in text (D220 to D223)
- [x] Searching all chats (D224, D225)

## Every default in Settings
- Goal: Every starting value and limit that shapes what JamJar does for the owner can be changed in Settings.
- Depends on: M7 and the suggested home page heading. Built before M5 by the owner's choice (D248).
- Exit check: The Go tests and the page checks for the new settings pass.
- Status: In progress
- Placed by: user

### Work
- [x] The new settings, with the rarely changed ones folded under More (D239 to D242, D244)
- [x] The sign-in limits, within safe ranges (D243)

## Thinking levels
- Goal: The owner picks how hard a model thinks, under every model picker, from the levels that model takes.
- Depends on: Every default in Settings.
- Exit check: `go test ./internal/thinking ./internal/llm ./internal/server ./cmd/thinking-list` and `npm run test:browser -- thinking.spec` pass, and the thinking-levels workflow runs once on GitHub.
- Status: In progress
- Placed by: user

### Work
- [x] The packed list of levels with its hash, and the program that renews it (D249, D250)
- [x] A level for each chat and each model in Settings (D251, D252)
- [ ] The workflow's first run, possible only once it is on main (D249)

## Deleting a chat
- Goal: The owner can delete a chat for good and keep the notes that came from it.
- Depends on: M7.
- Exit check: `go test ./internal/store ./internal/server ./internal/sandboxd`, `npm run test:browser -- delete-chat.spec` and `scripts/stack-check.sh` pass: a deleted chat and its folder are gone, and memory stays.
- Status: In progress
- Placed by: user

### Work
- [x] Delete a chat with its messages and files, and keep its notes (D255)
- [x] The small details of deleting a chat (D256)

## Copying and regenerating replies
- Goal: The owner can copy any reply, and ask for the latest one again without losing the first.
- Depends on: M7.
- Exit check: `go test ./internal/store ./internal/server ./internal/agent` and `npm run test:browser -- regenerate.spec` pass.
- Status: In progress
- Placed by: user

### Work
- [x] Regenerate the latest reply and move between the replies (D257 to D259)
- [x] Copy a reply with its formatting and as Markdown (D260)
- [x] The small details of both (D261)

## Graphs in replies
- Goal: A reply can show a graph, and the owner picks whether replies lean on visuals or on words.
- Depends on: M7, for the instructions it adds to.
- Exit check: `go test ./internal/agent ./internal/server`, `npm test` and `npm run test:browser -- charts.spec` pass: a reply draws its charts in both themes and at phone width, and picking Text changes what the model is told.
- Status: In progress
- Placed by: user

### Work
- [x] The Visual or Text setting and its words for the model (D276, D277)
- [x] The Chart part, with bar, line and pie charts (D278)
- [x] The small details of charts (D279)

## M5 Everyday sandbox software
- Goal: A job can use Python with its data and document libraries, Node, git, and the PDF, image and archive tools, and install more packages when its internet level allows it.
- Depends on: M1
- Exit check: `scripts/stack-check.sh` passes: it runs one command per tool on the agreed list inside the sandbox as a job's user, and each answers.
- Status: In progress
- Placed by: user

### Work
- [x] The everyday set built into the sandbox image, with no compilers (D43, D267, D42)

### Tracks
- Tracks: one track. A single piece, and the only work in this wave that changes the sandbox image. Built together with the internet levels below, by the owner's choice.

## Internet levels for the sandbox
- Goal: The owner chooses for each chat whether its commands are offline, reach only pip and npm, or reach any public website.
- Depends on: M5, built together with it.
- Exit check: `go test ./internal/internet ./internal/filter ./internal/agent`, `npm run test:browser -- internet.spec` and `scripts/stack-check.sh` pass: each level does what it says, and the home network and JamJar's own page are refused on every level.
- Status: In progress
- Placed by: user

### Work
- [x] The three levels, per chat behind the shield and with a starting level in Settings (D262, D264, D268)
- [x] The filter in its own container (D266)
- [x] Asking for a site, checked by the safety check (D263, D269)
- [x] Commands always checked on Full (D265)
- [x] No further sites while the web is off (D280)
- [ ] A try with a real model (D269)

## The Server section
- Goal: The public address and the limits of each container can be changed in Settings.
- Depends on: M5, by the owner's choice (D248).
- Exit check: `scripts/stack-check.sh` passes: a limit changed in Settings changes on the running container, and the helper refuses anything else.
- Status: Not started
- Placed by: user

### Work
- [ ] A Server section, last in Settings, with the address and the container limits (D245, D247)
- [ ] A small helper in its own container, the only part that controls Docker (D246)

## M6 Scheduled wake-ups
- Goal: A chat wakes at a time the owner approved, does its task with its whole conversation as context, and goes idle until the next time.
- Depends on: M2, M3. Built after M5 by the owner's choice.
- Exit check: `scripts/stack-check.sh` passes: a schedule proposed in a chat does nothing until approved, then wakes that chat; a blocked web call is skipped and reported; a schedule tighter than an hour is refused; and a chat past its compact target is summarised and still answers.
- Status: Not started
- Placed by: user

### Work
- [ ] Compacting: past a target set in Settings, starting at 300,000 tokens, the chat's own model summarises the oldest part (D175, D181, D182, D183)
- [ ] Schedules stored in the database, and a scheduler in the core that wakes the chat, once an hour at most (D172, D178)
- [ ] The agent proposes a schedule and the owner approves it; the page lists, adds, pauses and deletes schedules (D173)
- [ ] Scheduled runs skip a web call that would wait for the owner, and say so (D176)
- [ ] The smaller rules of wake-ups: time zone, missed and overlapping runs, pausing after three failures, marking new results (D180)
- [ ] A schedules switch on each chat (D185, D189), and whether new chats start with it
- [ ] The settings for compacting, schedules and looking back (D242)
- [ ] A chat history tool that gives a chat its own messages with their times, and today's date in every model call (D201 to D205)

## Suggested home page heading
- Goal: The home page greets the owner with a heading that suits the time of day and a recent chat.
- Depends on: M3. Built after memory and JamJar's own name, before M5, by the owner's choice (D238).
- Exit check: `go test ./internal/headings ./internal/titles` and `npm run test:browser -- home.spec settings.spec` pass: each part of the owner's day gets one heading, a bad answer or a switch turned off shows the plain one, and a picked model's heading shows on the home page.
- Status: In progress
- Placed by: user

### Work
- [x] A one-line summary of each chat, written with its title (D231, D237)
- [x] A heading written four times a day by its own model, with its switch, times, number of chats and time zone in Settings (D232 to D236)

## Later: closing ways around JamJar's limits
Asked for, not designed yet, and not given a milestone number. The owner placed it around milestone 8 or 9 on 2027-01-01, and chose to wait because other things worth blocking may turn up. They are added to this list.
- [ ] Refuse JamJar's own public address in the agent's browser, as the sandbox's filter already does (D266), so that the agent can't open its sign-in page and change its own permissions. Close this before JamJar goes on a public address, and before the browser can click or type. See "Asked for" in DECISIONS.md.

## Throughout
- D18 Every change reaches main through a pull request the owner merges.
- D20 Go tests use the built-in runner with testify's check helpers: set up in the skeleton.
- D21 One Go module at the root, laid out as recorded.
- D147 to D152 Provider keys and choices are set in the page; keys are stored encrypted. Only the public address and the generated keys live in the .env settings file.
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
- Gap: whether a passkey alone signs the owner in (D60), and the tool that drives a real browser in checks. Blocks passkeys in M4.
