# Design rules

These rules bind every change to JamJar's web page. They follow from the accepted entries in DECISIONS.md on accessibility, screen sizes, themes, styling, the parts library, icons and chat colours. Where a rule here and an accepted decision disagree, the decision wins and this file is wrong.

The values behind the names used here (every colour, size and duration) live in the page's theme files under `ui/src/theme/`. This file says what the names are for. It never repeats a value.

## Principles

1. **The chat is the unit.** One chat on screen at a time. Its colour and its title stay together wherever it appears.
2. **Waiting for you is the loudest thing on the page.** The only solid block of colour is a request that needs the owner's answer. Nothing else competes with it.
3. **Show the work.** Every step the agent took is listed in plain words, with its output one tap away.
4. **Never colour alone.** A status is always a shape and a word as well as a colour.
5. **Calm by default.** One page colour, one ink, one easing curve, one shadow. Motion only where something changed.
6. **Keyboard and phone are first class.** Every screen works from the keyboard and is designed at phone width first.

## Accessibility

- The page meets WCAG 2.2 level AA.
- Text contrast is at least 4.5:1. Control edges, focus rings, icons and lids are at least 3:1 against what they sit on. This holds in both themes.
- A new colour pair is added to the contrast check before it is used. A pair the check does not know is not allowed.
- Every pointer target is at least 44 by 44 CSS pixels, except a link inside a sentence. From `wide:` up, the bubbles in a chat's heading may be 36 pixels and a step's line 32.
- Every control shows the focus ring when reached by keyboard: 3 px, offset 3 px, in `ink` on the page, `on-jam` on a jam solid and `on-ink` on ink. Never remove it from a control. A text field, and the button of a Select, show it as one 3 px line over their own edge, in `danger` when a text field has an error. The search box above the chats has no border, and shows focus as one quiet 2 px line in `outline`. The message box shows it as one 3 px line on its outer edge, not around the text inside, in `danger` when there is an error. The page heading, which is given focus only so that screen readers start there, shows none.
- Focus order follows reading order. Only an open dialog traps focus, and closing it returns focus to what opened it.
- Every screen works at 320 CSS pixels wide and at 200% text size without sideways scrolling, except inside an output block, a reply's table or code block, or the numbers of a Chart.
- Streaming text is announced once, when the reply is complete, through a single live region. While a chat works, "still working" is announced at most every five seconds.
- Output from a chat is untrusted. A step's output is rendered as text. A reply is formatted from Markdown by the Reply part alone. Neither ever becomes raw HTML or loads a remote image.

## Words

- JamJar and its agent have a name each, and the owner can change both. Use JamJar's (`useServiceName`) above the chats and in the browser tab. Use the agent's (`useAgentName`) in a question, as the speaker of a reply and for anything the agent does in a chat. Messages about the program itself, and the signed-out pages, say JamJar.
- A chat is a "chat". Never job, task, run, thread or session. Names in the code still say job.
- The six statuses are always these words: Queued, Working, Waiting for you, Done, Failed, Stopped.
- A button says what it does: "Start a chat", "Allow this search". Never "OK", "Submit" or "Confirm".
- A name for a control is used once. An icon that says it is not followed by the same word.
- A request asks one question, then gives one or two sentences on why.
- An error says what happened and what to do next. Never a code alone.
- Sentence case everywhere. No exclamation marks, no emoji.
- Finished steps are past tense, running steps present tense.

## Colour

Colours are roles. Use the role, never a value.

| Role                                     | Use                                                                                           |
| ---------------------------------------- | --------------------------------------------------------------------------------------------- |
| `page`                                   | The page, fields, the selected row of the chat list.                                          |
| `surface`                                | The chat list, output blocks.                                                                 |
| `surface-hover`                          | A row or quiet button under the pointer.                                                      |
| `ink`                                    | Main text, primary buttons, the focus ring.                                                   |
| `ink-muted`                              | Secondary text: status lines, hints, times.                                                   |
| `on-ink`                                 | Text and icons on ink.                                                                        |
| `outline`                                | The edge of fields and switches.                                                              |
| `hairline`                               | Decorative dividers only. Never the only sign of a boundary.                                  |
| `danger`, `danger-tint`                  | Things that went wrong or cannot be undone. Never decoration.                                 |
| `chart-1` to `chart-5`                   | The series of a chart, or the parts of a pie.                                                 |
| `jam`, `jam-solid`, `jam-tint`, `on-jam` | The current chat's colour, at lid, block and background strength, and what sits on the solid. |

- Text is `ink` or `ink-muted`. Jam colours are never used for running text.
- A part never names a jam colour. It sits inside an element carrying the chat's `data-jam` and uses `jam`, `jam-solid` and `jam-tint`.
- `chart-1` to `chart-5` are the series of a Chart, always in that order, and nothing else. They are told apart with any kind of colour blindness, which a new set must be checked for. Words in a chart are `ink` or `ink-muted`, never a chart colour.
- A chat's colour comes from the chat's record. The page never chooses or changes it.
- Jam colours tell chats apart and mean nothing else. Status is the lid's shape and its word.
- `jam-solid` is only for a request that waits on the owner.
- Light and dark are the same roles. The page follows the device unless the owner overrides it. Nothing is styled for one theme only.

## Type

- Titles use the display face (`font-display`) at `text-title-sm` to `text-title-xl`. At most one `text-title-xl` per screen.
- Everything read uses the sans face (`font-sans`): `text-body` for messages, `text-ui` for controls and rows, `text-small` for status lines, hints and errors. Nothing is smaller than `text-small`.
- `font-mono` with `text-output` is only for sandbox output, commands and code in a reply.
- Emphasis is weight: `font-semibold` for labels, `font-bold` for buttons and the selected chat. No italics for emphasis, no underline except on links and on the words a search found, no capitals for emphasis.
- A reply, with its thoughts, tables, charts and code blocks, uses the full width of the conversation. Other running text is at most `max-w-prose` wide.
- A reply's own headings sit below the chat's: `text-title-sm`, then `text-title-xs`, then bold and semibold `text-body`. Its italics show as `font-semibold`.
- A link in a reply opens in a new tab, and only web and email addresses become links. A picture in a reply becomes a link. The owner's own messages are shown as typed.
- Fonts are packed into the build. The page never loads a font from another host.

## Space, size and shape

- Spacing comes from the scale only: 1, 2, 3, 4, 5, 6, 8, 10, 12, 16.
- Controls are `h-control`. The bubbles in a chat's heading are `h-control` and `wide:h-control-sm`.
- Lids are `size-lid-sm` in the chat list, `size-lid-md` on a phone and `size-lid-lg` in a heading from `wide:` up.
- Buttons, fields and switches are `rounded-pill`. Blocks use `rounded-sm` to `rounded-xl`.
- Boundaries are colour fills and 2 px outlines. `shadow-float` is the only shadow and is only for things that float over the page: menus, popovers, dialogs, toasts.
- There is one breakpoint, `wide:`. Below it the page is one column with a top bar holding the way back to all chats, lids for up to two other chats that need the owner, and the model. From it up the chat list sits beside the conversation.
- On a chat's screen the JobHeading and the MessageBox stay fixed and the conversation scrolls between them. It opens at the newest message, or at the top of a request block that is taller than the space. In a window under 30rem tall nothing is fixed.
- The JobHeading is small because it is fixed: `size-lid-lg` with `text-title-xs` from `wide:` up, `size-lid-md` with bold `text-ui` below it. It shows the lid and the title, and the status word is for screen readers and on hover. Below `wide:` the buttons move under the title when it would have less than `container-number`.
- The Start screen's question sits in the middle of the page with the message box right under it. Below `wide:` the box sits at the bottom edge, as in a chat, and the question and the shield are in the middle of the space above it. The box is the same one as in a chat: one line that grows with the text. The question that asks for the owner's name is laid out the same way.
- A conversation is at most `max-w-conversation` wide, the Start screen `max-w-start` and every other page `max-w-measure`.
- The chat list is `max-w-sidebar`: the name on top, the search and New chat, one line a chat, and the owner at the bottom: the first letter of their name in a circle, the name, and Settings. Pressing the name changes it.
- While Settings is open its list of sections takes the chat list's place, with an arrow back to the chat the owner came from. On a phone Settings opens as that list, each row with what is chosen, and a section fills the screen under a top bar with its name.

## Motion

- Hover and press changes take `duration-fast`, things appearing `duration-base`, the lid's button popping up `duration-slow`, all with `ease-standard`.
- Only three things move on their own: the arc on a working lid, the spinner on a busy control or step, and the dots of Thinking, which fade in turn.
- Under `prefers-reduced-motion: reduce` all three stand still and every transition is instant.
- Nothing flashes, bounces or slides across the screen.

## Styling

- Styles are Tailwind classes from the theme. The theme clears Tailwind's own scales, so a class exists only if the design system defines it.
- Every area that scrolls is `relative`, so words hidden for screen readers stay inside it and cannot make the whole page scroll.
- Arbitrary values in square brackets, such as `text-[13px]` or `bg-[#fff]`, are not allowed.
- Parts do not write inline `style` attributes, because they bypass the theme.
- A new value is added to the theme and its token file first, by pull request, with a usage note. It is never typed into a part.

## Parts

- Use an existing part before making a new one: Button, Link, Field, MessageBox, Logo, LogoField, ChosenFiles, FileName, Switch, Segmented, TextArea, Select, SearchSelect, Lid, IconButton, IconLink, Panel, ChatModel, ChatPermissions, ChatMemory, ChatList, JobList, Owner, NameForm, JobHeading, JobBar, Message, Reply, ReplyActions, Step, Thinking, Thoughts, Chart, RequestBlock, NoteRequestBlock, Banner, Toast, EmptyState, Dialog, Menu, Rows, ListRow, ModelRow, NumberRow, IconToggles, InstructionsBox, Fold, AddButton, Well, Section, EntryCard.
- Parts with complex behaviour (dialog, menu, select, searchable select, popover, tabs, toast) are built on React Aria Components and styled with theme classes. They are never built by hand.
- Stopping a chat, marking it done and ending a device's session act at once, with no confirming dialog. A Dialog is for removing something that cannot be got back.
- The button on an EntryCard is the full width of the card, and the card carries no explanatory lines.
- One primary button per view. Danger buttons are outlined, never filled, never first in a row and never the default.
- A disabled control that the owner may need to understand uses `aria-disabled` and stays focusable, with the reason in text nearby.
- A field always has a visible label, except the message box, whose label is for screen readers only. Placeholder text is never the label. An error sits under its field, names the fix and is tied to the field for screen readers.
- The message box holds one filled round button, which is Stop while the chat works and the box is empty, otherwise Send, and a quiet paperclip. Files to send sit at the top of the box, each with its size or its progress and a cross to take it out. One that could not be added is outlined in `danger` with the reason. What is typed, and the files JamJar holds, wait in the box of their own chat or of the Start screen until they are sent or taken out, also after the page is closed. Nothing in the chat list marks them. A file that JamJar has cleared since is shown as one that could not be added.
- What a chat can do sits behind a shield: switches for Web, Safety check and Commands, level with each other. Under Commands, while they are on, a Select named Internet for commands holds Offline, Limited and Full, with the sites this chat has opened under it. While the web is off, the opened sites are not shown. No line explains a level. The shield is struck through while the safety check is off. When the web or commands are off, icons of what is still on stand beside it: a globe or a terminal window, or a speech bubble when the chat can only answer. While commands have full internet, a signal icon stands last, also when nothing is off. On a phone the switches are in the chat's menu, and the shield shows beside that menu only when something is off or commands have full internet.
- Memory has its own button beside the shield: a brain, struck through while memory is off, with the switch in a Panel. On a phone the switch is in the chat's menu, and inside a chat the button shows only while memory is off.
- The paperclip is hidden in a chat whose commands are off.
- A setting is one row of Rows: its name on the left and its control on the right, with a rule under it. On a phone a wide control goes under the name. A line that states the obvious is left out.
- Settings that are rarely changed sit in a Fold named More at the end of their section, closed at first. A number is a NumberRow with its unit after it. Its range shows only when a typed number is outside it. Beside a value that was changed, a quiet arrow named "Back to" and the starting value puts that back.
- A model picker holds the provider, the model and, for a model that takes thinking levels, a Select named Thinking, in that order. Its first choice is "Model's default". A panel stays open after picking such a model, and closes once a level is picked.
- IconToggles is a row of on and off choices that each have an icon the page already uses. One that is on is filled, one that is off is outlined.
- Changing, removing and signing out are quiet icon buttons in a row, each with a name that says what it acts on. An AddButton sits at the right of its Section's title and opens a form on a Well, with Save and Cancel.
- Segmented is a choice of two to four short words side by side. The chosen one is filled and bold. When the row is narrower than `container-name` on a phone, as at very large text, they stack in one block with `radius-md` corners.
- Settings are saved as they are changed, except the instructions, the boxes of the safety check, a note, the owner's name, the password, and a provider's key or address, which have a Save button.
- Deleting a chat is the last row of the chat's menu, in `danger`, below a line when other rows are above it. It asks in a Dialog first.
- A Panel opens under its button. Its `form` width is `w-panel`; its `menu` width fits its rows, and is `w-panel` on a phone.
- Steps take one line each, and the one at work shows its output. When a turn is over they fold into one line with the time, the count and any failures, unless the owner switched folding off.
- While a chat waits for its model, Thinking stands where the next words will appear: three dots, and a heading for screen readers. Once the model shares a thought, the dots carry a caret and open to show it. They go when words arrive or a step starts.
- Thoughts stay as one quiet line above what came of them, with three still dots, the word Thoughts and a caret, and fold away with the steps. They show as plain text in `ink-muted` beside a rule, closed at first. Once the owner opens the newest, each new one opens by itself until they close it or leave the chat.
- A web call and a request to open a website carry a globe, and a command that was checked a terminal window, then who decided it: a shield for allowed, a struck-through shield for refused, a person for the owner.
- In the chat list only a chat that waits for the owner or has failed shows its lid, at the right. No row shows a time; hovering gives it. The chat with the latest activity comes first. Those chats come first, waiting before failed, and a rule divides them from the rest. The two parts are lists named for screen readers.
- The heading of the chat list holds a magnifying glass and a plus. The magnifying glass turns the heading into a search box with a cross, and the results take the list's place: the title and time, then the words around the match.
- Under a finished reply sits one row of quiet icon buttons, ReplyActions: copy, then under the latest reply regenerate, then, once a reply was regenerated, arrows either side of its place, as in 2 / 3. An arrow with nowhere to go is faded. Copy turns into a check for two seconds.
- A suggested note is a quiet block on `surface` with a check and a cross, never `jam-solid`, because the chat doesn't wait for it. The same suggestion stands first in Settings, under Memory, which shows how many wait.
- A lid always has its status word beside it or as its accessible name.
- A switch shows the word On or Off beside its track. At very large text both move together to a line under the name. A chosen option of Segmented is bold as well as filled. State is never colour alone.
- EntryCard is the only card, and only on signed-out screens. Signed-in screens draw boundaries with rules and fills.
- Inside a RequestBlock, the exact call and the chat's own reason sit on `jam-shade`, the reason in quotation marks. With the safety check off the block is compact: the question, the call with its icon, Deny and Allow.

## Charts

The Chart part draws a graph in a reply. The model gives the kind, the title, the unit and the numbers in a code block marked `chart`. The part alone decides how it looks, and a model can't pick colours, sizes or type.

- There are three kinds: bar to compare, line for change over time, pie for up to five parts of a whole. A pie with more parts, or a line with one point, is drawn as bars.
- A chart is a `figure` in the flow of the reply, the full width of the conversation, with no box around it. Its title is `text-ui font-semibold`. Everything else in it is `text-small`, with numbers in `tabular-nums`.
- Series take `chart-1` to `chart-5` in order. One series is always `chart-1`. There are at most five, and never two scales in one chart.
- Bars lie on their side, so that names are readable on a phone: the name, the bar, the value. They start at zero, square there and rounded at the other end, `h-4` for one series and `h-3` for several. The chart is a table underneath, so a screen reader reads every value.
- A line chart is `h-chart` tall, with 2 px lines over `hairline` rules and round numbers up its side. It starts at zero unless the values sit close together well above it. Above it stand the names with their values at the last point, or at the point under the pointer or finger. Each line also has its own shape there, so that colour is never the only sign. Numbers, a Fold under it, holds every value in a table, for the keyboard and screen readers.
- A pie is `size-pie`, starts at the top and runs clockwise. Its parts are divided by a 2 px gap in `page`. Beside it, or under it on a phone, each part has its name, share and value.
- Money with pence has two decimals, as in £49.50. Whole amounts have none.
- A value that is missing says "None given" and leaves a gap. It is never drawn as zero.
- With several series in bars, or in a pie, a square in the series' colour stands before its name.
- While a chart is being written, one quiet line says "Drawing a chart." A chart that can't be drawn says so and shows what was written as a code block.
- Nothing in a chart moves. A chart's words are untrusted and are shown as text.
- Another kind of chart is a new drawing inside the Chart part, added here first. Never a charting library's own look.

## Logo

- The logo is the jar with a face, drawn once in `ui/src/theme/logo.svg` with its own colours, the same in both themes. The browser tab uses the same file.
- The owner can put a picture of their own in its place in Settings. It then shows in the bar above the chats and in the browser tab, fitted whole into the same square. An EntryCard always shows the jar.
- It stands only beside or above JamJar's name: in the bar above the chats and over an EntryCard. Settings also shows it in its LogoField. It is hidden from screen readers there, because the name follows it.
- It never moves, never shows a status and never stands for the agent in a chat.

## Icons

- The six lid drawings are JamJar's own and are the only place a status is drawn.
- Every other icon is from Phosphor in the bold weight. No other weight and no other set. The struck-through brain, which Phosphor lacks, is its brain with a line across it.
- An icon beside a label is decoration and is hidden from screen readers. An icon on its own has an accessible name, and shows it on hover through `title`.
- Prefer an icon to a word for a control that is always in the same place.
