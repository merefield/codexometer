# Codexometer: your retro Codex session command centre

[Codexometer](https://github.com/merefield/codexometer) is a retro terminal dashboard and **session command centre** for [Codex](https://github.com/openai/codex). Keep it beside your working sessions to see who's busy, who needs attention, and how much quota you have left. With a shared local app-server, Sessions also lets you answer questions, respond to supported command and file-change approvals, and send follow-ups—all from one place. Quota, token-usage history and model benchmarks remain a tab away.

![codexometer|690x454](upload://xcWugpZYodk0zuFVYsDzluTemtf.png)

## Why use it?

`/status` is useful, but it lives inside the session where you are working. Codexometer keeps quota visible without interrupting that work, while Sessions brings several sessions together so you can inspect the latest context and, where live controls are available, respond without hunting through CLI tabs.

It is useful when you want to:

- keep quota and reset timing visible without interrupting your current task;
- see whether local Codex sessions are active, waiting for input, or awaiting approval;
- press **F** in Sessions to filter live sessions by name, directory or ID, or **R** to search saved sessions by name on a shared app-server;
- answer supported questions, approve commands deliberately, and send follow-ups from one session command centre;
- keep track of completed replies that still need reviewing, with shared read state where Codex supports it;
- understand locally observed token activity and API-equivalent cost;
- explore up to a year of account token history, peak days, and activity streaks;
- compare available models and reasoning levels on the same checked tasks; or
- inspect how a benchmark was solved rather than seeing only a final score.

The interface runs locally in a terminal, with clickable and hover-highlighted controls, keyboard shortcuts, responsive layouts, five colour themes, and 16 languages with 17 locale options, including Brazilian and European Portuguese. Extra rate-limit windows are accommodated as Codex returns them. Your main tab, theme, Quota view, benchmark filter, ranking and global Sessions detail preferences survive restarts.

## What does it show?

The interface has four main tabs. On the **Pie** quota view, compare quota used
with time elapsed by reading the slice and its outer reset ring clockwise from
12 o’clock.

- **Quota** — switch between Bars, Pace, Pie, Fuel Tank and Resets, plus Thresholds when quota step-down profiles are configured. See countdowns, reset dates and a pace-aware health signal. The Pace graph plots consumption against elapsed reset-window time, with a diagonal steady-use reference: above it means usage is ahead of pace. Both terminal and browser trace observed history and project consumption trends. The terminal uses Braille lines and dark colour bands; the browser uses smoother SVG with directional arrows. Learned API-equivalent estimates show both current spend and what 100% of a primary quota window might represent, with conservative confidence and a pricing-source/date footer when space permits. Eligible banked resets can be redeemed with a separate confirmation click.
- **Sessions** — your session command centre, combining per-session context and eligible live reply/approval controls with metrics and scrolling, auto-scaling graphs on a shared 30-second tick. Compare local token shares, model calls, activity, output size, and time to first token; explicitly linked subagents are folded into their parent session. The **SESSION TOTALS** readout has **Zero** to start a fresh measurement baseline and **Close All** to dismiss listed rows while keeping measurements and Codex sessions running. Page through sessions or dismiss individual rows with `[×]`: fresh activity brings them back.
- **Usage** — explore OpenAI account token history in a GitHub-style daily activity grid, weekly bars, or a cumulative graph. Choose 6 or 12 months (26/52 weeks), browse older periods, and see lifetime tokens, peak usage, longest turn, and activity streaks. **Breakdown** and **Windows** views, in both terminal and web, show OpenAI's available daily model/surface/feature detail and historical allowance windows. Relative usage, credits, tokens and allowance percentages remain clearly separate. History is fetched directly from OpenAI on each run, with no local usage ledger. Unavailable data and approximate periods are labelled rather than guessed.
- **Benchmark** — run programmatically checked challenges across selected model and reasoning-level combinations, then compare outcomes, wall time, tokens, estimated API-equivalent cost, and rankings.

Use `Tab` / `Shift+Tab` or the mouse to navigate primary tabs, and `v` to cycle the clickable view subtabs within Quota or Usage. Usage keeps its range/grouping controls separate from those views; web offers matching view subtabs. Quota refreshes every minute by default. Passive monitoring and history views do not start model turns; explicitly sent follow-ups and benchmark runs do consume model usage.

Click the **Codexometer title** to jump back to Quota’s Bars view. The **version label** links to that version’s release highlights through your terminal’s hyperlink support, using its link-opening gesture, such as Ctrl-click in Windows Terminal or Cmd-click in Ghostty.

## Sessions: your session command centre

The terminal has a compact summary strip for tokens, visible sessions, active sessions,
and working/approval/input/error/inferred-check counts. A reserved navigation row keeps
the session layout steady as requests arrive or clear. Completion pills follow
approvals and input requests in the calmer theme-primary colour: your result is ready,
but a reply is not necessarily required. Theme-coloured attention buttons
take you straight to a waiting approval, input request or completed turn—even from another
session's full detail. They share a reserved row, progressively shortening labels
while retaining session IDs before resorting to an overflow button.
On the full-detail page, the open session's pill has **>…<** markers without shifting its neighbours.
On tall terminals, full detail retains the summary too. As space runs short,
the summary disappears before the attention strip so text and action controls
keep priority. These shortcuts navigate only; they never approve or send for you.

**Keep track of unread results:** on supported shared app-servers, **TURN COMPLETE** stays bright and its completion pill remains until you review the reply. Deliberately select a row in **wide detail** and keep its reply visible for **three seconds** to mark it read. Selecting another row, leaving wide mode, hiding the reply or receiving a newer result cancels the timer. Split previews, bulk Cycle, restored layouts and hover leave results unread. Explicitly opening full-screen Detail marks the visible latest completed reply read immediately; a result arriving while Detail is already open still needs a fresh review gesture. Reading an older turn cannot acknowledge a newer one. Codex saves these receipts and shares them with supported native clients, so they survive restarts. Read-only web mode displays this state without changing it. Older setups retain their existing completion behaviour.

**Zero or clear the list:** `(Z)ERO` (`z`) starts a fresh measurement baseline and restores dismissed rows. `CL(O)SE ALL` (`o`) dismisses all matching rows; `CLEAR CHEC(K)` (`k`) dismisses only matching `CHECK*` rows flagged for inferred inactivity. Both include off-page matches without stopping sessions or resetting measurements. Later activity can restore a dismissed row. Dismissal is immediate by default; strict confirmation mode adds a second action.

**Start or pick up a conversation:** in Sessions, press **N** for a blank draft or **R** (or use `/resume`) to find an older conversation. Saved names are searchable regardless of case, with last-updated ages and Markdown previews. `/resume <name>` opens the picker filtered by name; use a full session UUID to target an exact match. In a new draft, check or edit the working directory. If Codex hasn't made a trust decision yet, the terminal can show the exact folder for you to review with **Trust & send**. The browser still requires an already-trusted folder. Closing an unsent draft creates nothing. These controls need a shared Codex **0.170.0+** app-server signed in to ChatGPT on macOS, Linux or WSL. New session is a Sessions button, not a `/new` slash command.

On Codex 0.176.0 or newer, Codexometer explains if workspace policy blocks creating a session or loading a saved one. The policy doesn't block reading saved previews or opening sessions Codex has already loaded.

**Look inside a session:** click its **Agents** count or use `/subagents` to read linked workers’ attributable completed turns without switching the parent composer or approval target. Use `/ps` to see background terminals and refresh the list without stopping any process.

**Follow a session link without losing your place:** click an underlined Codex thread link in a reply or transcript, or press **L** in the terminal to pick one. Preview a saved session or verified sub-agent, then press **Esc** or choose **Back** to return to your reply and draft. This also works in read-only web mode. Previewing doesn't start work or mark a reply read; opening or resuming the target is a separate action. Requires a shared Codex **0.170.0+** app-server signed in to ChatGPT.

Optional quota step-down profiles are available in the terminal and writable web interface:
configure `--quota-step-down PERCENT:MODEL:EFFORT[:SPEED[:ask|auto]]`, then follow a
**QUOTA THRESHOLD** pill to review the proposed settings for that session.
Configuring any steps also reveals **Quota → Thresholds**, after Resets, in the terminal
and web dashboards, giving you a compact overview of every trigger and clearly
marking the active and next model profile. It stays hidden on normal launches.
Review and apply individually, or skip. Applying requires confirmation by default;
skipping is immediate unless strict confirmation mode is selected. A session can have separate pills for
its Codex request and quota review; each opens the corresponding detail, with
Codex requests ordered first. Completion pills wait until outstanding reviews
are handled. The default `ask` mode requires approval; opt into `auto` per
threshold to apply the profile once per session for subsequent turns without
prompting. Already-matching sessions are left alone and failed updates are not
automatically retried. Applied settings are not rolled back when Codexometer closes.
Browser profile reviews require `--web --web-control`; quota pills open the
session's full detail beside its native Codex requests, with confirmation
before applying under the default policy. Read-only web mode cannot apply profiles.

Start with the session that needs you. A **WORKING** badge in its telemetry box blinks only its ball, keeping the text steady; completion and attention states take priority. Recent activity alone is not treated as proof of work. Compact and wide detail panels keep content headings such as **LAST REPLY** or **APPROVAL REQUEST**, while full detail puts the session status in its box title without repeating it in the body.

Lots of sessions in one terminal? Moving the mouse across the list no longer queues a redraw for every position. When a wide preview has only one line to spare, you see the reply or live activity instead of a long session ID.

Below each session's token count, the latest observed model, reasoning level and Fast setting take priority—for example, **gpt-6-astra medium fast**. These are recorded selections, not proof of the delivered backend model or speed; unavailable fields are omitted. **AVG TOK/MIN** shows average observed usage since measurement began rather than instantaneous generation speed. Total and per-session rates refresh together every five seconds, not on mouse movement or keypresses.

Give each session as much space as it needs. The selected terminal row gets roughly twice the height of other rows when space permits, while preserving their minimum height and the page size; the browser allows twice as much reply-text height for its selected row. Select a session with `Up`/`Down`, then use `Left`/`Right` for less/more detail: **graph only ↔ split detail/graph ↔ full-width detail ↔ full-screen detail**. Clicking the left/right half of that row’s detail/graph area does the same thing, without wrapping at either end. Only that session changes; approval buttons and reply editors keep their own actions. From full-screen detail, Left or Escape returns to the Sessions overview with the same session showing full-width detail. While typing, arrows edit your text. Escape leaves an idle editor; during an active turn, Escape requests interruption and Ctrl+C leaves the editor without interrupting.

Global **C(Y)CLE** (`y`) first matches every listed row to the most detailed current overview layout, then cycles them together through graph only → split detail/graph → wide detail → graph only. It includes off-page rows matching the current filter and never opens a session’s full-screen Detail page. Cycling preserves selection and ordinary drafts without marking results read. The global choice survives restarts; individual terminal row layouts and dismissals are temporary.

Prefer visible controls? Click **[←] [→]** at the top-right of each row's rightmost box to adjust detail, or **[↑] [↓]** in the Sessions header to select sessions. Unavailable directions are dimmed. The session-selection buttons stay out of full-screen detail, where Up/Down scroll the text; tiny boxes fall back to keyboard and background clicks.

On wide terminals, telemetry boxes cap at 40 columns so the reply and graph get more room. In wide and full detail, the blank row immediately above the composer is clickable, as are the keyboard hints beneath it.

Take useful text with you: **[ (C)OPY ]** sits at the bottom-right of split, wide and full-detail boxes containing **LAST REPLY** or **LAST ACTIVITY** text, when space permits. Copy works during a run as well as for replies recovered at startup, capturing the text at the moment you press it. Usable Copy buttons match their panel border colour in Sessions and Benchmark, highlight on hover, and flash when clicked or activated with `C`; an unavailable Benchmark matrix Copy button stays dim. The shortcut targets the selected session only while its detail is shown; approval confirmation and composer typing retain their own controls. Questions and approval commands stay separate. Translated labels embed C where natural, otherwise showing it separately.

To take just a snippet, drag across visible output in any terminal detail pane. The selection briefly highlights and a centred footer badge reports the character count. A normal click still navigates or opens links, and **Copy** still takes the whole available reply.

Long full-screen replies scroll with Up/Down, Page Up/Down or the mouse wheel; leave the composer first to restore keyboard scrolling (Escape when idle, Ctrl+C during an active turn). Copy includes offscreen text from the entire sanitized, bounded reply available to Codexometer—not an unlimited conversation transcript—and uses the same terminal clipboard support as Benchmark Copy. Copied text follows your terminal and operating system's normal clipboard retention.

Replies and commentary display *italics*, **bold**, inline code and tables. A wide table becomes labelled rows in a narrow terminal and scrolls sideways in the browser. **Copy** gives you the original Markdown, not a drawing of the table. Commands and diffs stay literal.

Queued work moving too quickly to read? In terminal full detail, use **Alt+Left / Alt+Right** (**Opt+Left / Opt+Right** on macOS) or **Previous / Next / Live** to browse up to ten recent completed prompt/reply excerpts per session. Leave the reply editor first: Terminal.app and Ghostty’s default Option-arrow word-movement sequences navigate history when the editor is unfocused and edit words while typing. History controls appear when retained turns can be browsed, with unavailable directions dimmed. The answer you're reading stays pinned while newer turns run; scrolling and Copy follow that answer, while approvals and composing always target the live session. Shared app-server history can recover quick completions and reload recent replies after restarting; older setups retain only replies observed during the current launch. No conversation history is written to disk by Codexometer.

If an approval request is too long for inline controls, a highlighted **APPROVAL — OPEN DETAIL →** warning takes you to the complete request. Dismiss another session or enlarge the window and the buttons reappear automatically when there is enough room to review the request safely.

File-change approvals include a scrollable diff review: file paths, old/new line
numbers, green additions and red removals, in both terminal and web detail. With a
shared app-server, approve once, decline, or reject and stop
the turn. These one-time decisions are immediate by default; strict mode adds confirmation. Read-only web mode can show the changes without enabling decisions.
Missing or unsafe patches and broader directory grants stay in Codex—no blind approvals.

**Choose the scope of an approval:** **APPROVE ONCE** appears first when Codex offers it and acts immediately by default. Broader **ALLOW FOR SESSION** and **ALWAYS ALLOW PREFIX** decisions show their scope or exact persistent rule and require confirmation by default. Numbered shortcuts follow the displayed order; strict mode also reviews one-time approvals, declines and stop decisions. When confirmation is required, use `C` or click the confirmation button. For Approve Once, terminals with detected Kitty keyboard-protocol key-release support also allow its number, release, then the same number again. Confirming a broader grant requires `C` or a click. Confirmations expire after five seconds; follow the hint on the button. Unsupported or incomplete requests remain in Codex.

Terminal-input approvals show the target terminal, its start directory and the exact proposed input with visible escapes. Send that input once or cancel it; strict confirmation mode adds review. Additional permission requests remain in Codex.

Managed network approvals show the requested host and protocol, with only the choices Codex offers: one-time access, a conversation grant, or a persistent allow/block rule. Both persistent choices require confirmation by default.

**Approve MCP/app tools:** terminal and writable web Detail show the server, supplied tool/app identity, request and arguments. Approve once, allow for the session, always allow the tool, or cancel its call. Reusable grants appear only when Codex offers them and require confirmation by default; the launch confirmation policy applies. Read-only web can show the review. Other MCP forms and authentication requests remain in Codex.

**Managed human checkpoints:** Codex 0.167+ can require fresh human approval under a managed command policy. The terminal and writable web interface label these **HUMAN APPROVAL REQUIRED** and offer the supported one-time approve, decline and stop decisions. Session-wide and persistent grants cannot satisfy them. Every request needs an explicit human action, including with `--confirmation none`; strict mode adds a separate review step. Passive monitoring and read-only web mode leave these checkpoints to a capable native Codex client.

**See what Codex reviewed and why:** Sessions shows the native verdict, risk and rationale beside the command they belong to, with Codex’s assessment of user authorisation when available. The review clears when the displayed command changes or the turn ends; it never takes over **LAST REPLY**. Use `/permissions` to choose the permission profile, policy and reviewer within managed restrictions.

If Codex denied an action, `/approve` lets you inspect it and consent to **one retry**. That doesn’t run the command or bypass native review. Denials are held in memory on the current shared-server connection. Inspection is still available with `--confirmation none`, and mandatory human checkpoints remain human. Sessions shows the reviewer’s token activity, but [ChatGPT Auto-review safety checks do not count towards plan limits](https://help.openai.com/en/articles/11369540-using-codex-with-your-chatgpt-plan). Auto-review does not guarantee that only low-risk actions will pass.

**What's Codex doing?** The animated dots in Sessions can now tell you. With a shared app-server, look for the current plan step, agent waits, searches, image generation, compaction or retries. Codex 0.180.0+ can also relay progress from supported MCP tools. In terminal and web detail, the latest update replaces the previous one without interrupting the reply. In the terminal the dots sit above FOLLOW-UPS, and “Text sent ...” and “Decision sent ...” linger briefly. A real approval or question always takes priority.

On a shared-server session ready for input, the selected full-width detail row also offers a follow-up composer when there is room for the complete context. Click or press Enter to write, Enter to send while idle, and Escape to leave an idle editor. Smaller panels and structured questions keep full-screen detail as the fallback.

**Type a command straight through:** type `/goal` and a space to see the options, then keep typing: `/goal resume` narrows the list to **Resume goal**. Browsing doesn’t run it. In the terminal, Up/Down highlights, Tab completes, Enter selects and Escape closes the popup without losing your draft. The terminal and writable web composer use the same choices for a loaded shared-server session. Unsupported commands aren’t sent as prompts; use `//` for a literal leading slash.

**Change models without interrupting a turn:** choose a model and reasoning level with `/model` while the session is working, or type the model ID with `--reasoning` and `--speed` together. **MODEL SET // NEXT TURN** means Codexometer verified the new setting in Codex. The running turn carries on unchanged, and you don’t need to leave Codexometer open for the new setting to take effect. On Codex 0.169+, model and speed choices come from the session’s saved provider.

You can also rename a working session or change its speed for subsequent turns. On an idle session, `/plan` enters native Plan mode, and `/plan <prompt>` sends a prompt in that mode in one step. `/usage` opens Analytics or Resets; `/usage weekly` jumps straight to the weekly chart. The command only navigates; it cannot redeem a reset. In Balanced mode, an already-active permissions preset does nothing and a verified switch to a narrower sandbox can apply directly. Broader or uncertain changes still need review, and permission changes are blocked while Codex is waiting for human approval or input. Skills, apps, MCP tools, hooks and experimental flags remain browse-only.

Want to know whether your favourite CLI command works here? The [slash-command support guide](https://github.com/merefield/codexometer/blob/main/docs/slash-command-support.md) separates working commands such as `/approve`, `/resume` and `/ps` from proposals such as `/status`.

**Keep your goals in sight:** `/goal` inspects, sets, edits, pauses, resumes or clears a session’s goal and manages its total token budget. Goal status sits below session-row statusline fields and before COPY in the full-detail footer: **PURSUING GOAL**, **GOAL STALLED**, paused, limited or complete. These are official Codex states, separate from whether a turn is working or waiting for input; stale observations are labelled. Goal-capable shared app-server required; writable web mode is needed for browser changes. Creating/resuming a goal can start work and spend quota immediately. Pause/clear do not interrupt an already-running turn. In Balanced mode, pausing needs no extra confirmation and reports if it cancels a scheduled resume. Other goal changes still ask for confirmation by default. Writes are freshly checked and never automatically retried.

Running low? In `/goal`, choose **Resume after quota recovery** while a goal is active or usage-limited. Keep Codexometer open and it can resume that same goal once Codex has reported a quota stop and fresh quota is available in the same account and, when reported, the same workspace. If Codex reports that ordinary usage is blocked or unknown, the trigger waits. It’s a one-shot trigger you can cancel from session detail; it never spends a reset credit.

Short on terminal space? Click the **Follow-ups** badge to see that session’s queued prompts, scheduled prompts and goal resume. Press **Esc** or click **Close** to go back without touching your draft or queue.

**Choose your confirmation policy:**

| Setting | Behaviour |
|---|---|
| Omitted (or `--confirmation balanced`) | Balanced default: narrow actions apply directly; broader changes require confirmation. |
| `--confirmation none` | Skip extra confirmations, except quota-reset redemption, granting folder trust and granting Full Access. Native denial inspection still precedes an explicit Apply action. |
| `--confirmation require` | Confirm substantive actions; viewing, navigation and local display preferences stay immediate. |

The setting applies to that launch only. **Quota resets, folder trust and Full Access stay guarded.** Native `/approve` still opens the complete denial for inspection before an explicit Apply action, even when extra confirmations are disabled. No mode auto-selects or auto-approves a request, enables browser writes without `--web-control`, or bypasses Codex permissions, current capabilities or replay checks. Reviews identify the actual destination, including a linked agent answering a question, and mask secret answers. Failed or uncertain writes are never automatically retried. Confirmation descriptions elsewhere in this post assume the balanced default.

**Your own status line:** full session detail has a configurable footer for model/reasoning, speed, tokens and directory. `/statusline` offers checkboxes, ordering and a live preview; choose multiple fields or hide it entirely. The settings belong to Codexometer and persist as display preferences. Web's footer configuration also works in read-only mode.

**Schedule the next move:** experimental full-detail scheduling (Ctrl+S, also in writable web mode) offers a delay, a calendar date/time, or confirmed quota recovery. A clickable **TRIGGER SET** pill and session label open session detail with the saved prompt, timing and controls. Edit with Ctrl+S, delete with Ctrl+D, or request Send now with Ctrl+N and confirm with Ctrl+Y under the default policy. `--confirmation none` skips that extra review; strict mode also reviews trigger deletion and ordinary reply/queue actions. The scheduling form retains its explicit Confirm Schedule / Save Changes action. It is fully keyboard navigable; buttons work too. Requests follow session settings and wait for an eligible idle session with quota available. Keep Codexometer running: the queue is memory-only, closing the process cancels it, and uncertain sends are never automatically retried. It does not redeem reset credits.

## Quota estimates, resets, and session attention

With Codex 0.175.0+, a default gateway with a configured usage endpoint can report monthly spend instead of ChatGPT quota. The terminal and browser display it in USD, without a gauge for uncapped spend. Gateway spend does not count towards ChatGPT quota recovery or enable a quota reset.

API-equivalent figures are workload-dependent estimates, not your subscription’s cash value or a statement of OpenAI’s private quota formula. They need clean observed quota movement to learn, show uncertainty, and restart learning when Codexometer is relaunched. Pricing uses published input, cached-input, and output rates where the model and usage are known; missing data is not treated as free.

Quota API-EQ also accounts for **requested Fast-mode premiums** on supported maintained models, per response, including applicable cache and long-context pricing. `TIER*` marks requested-tier estimates; `STD 100%` provides a standard-price comparison when space permits. Missing tier evidence is flagged `STD?` or `TIER*?` with LOW confidence. These are not confirmed charges: the observed data does not expose the actual billed tier, and quota percentages are never multiplied. Benchmark rankings remain standard-price comparisons. See the [Fast-mode estimation guidance](https://github.com/merefield/codexometer#service-tiers-and-pricing-uncertainty).

The reset button appears when Codex reports an available reset and a quota window is at least **80% consumed**, or a known reset expires in **less than 72 hours**. Change the usage threshold with `--reset-threshold 60`. The **Quota → Resets** view is always accessible and shows available credits, grant dates, expiries and descriptions when supplied. A separate amber expiry countdown beside the button opens this view without arming confirmation; it shortens or moves to another row on narrow terminals. Click the reset button once to open this view and reveal confirmation, then again within ten seconds to redeem; `Esc` cancels. Codexometer targets the soonest-expiring credit it can identify, keeping that credit fixed through confirmation and retries. If details are missing, it reports that limitation and lets the backend choose. A reset refreshes eligible quota and changes the weekly reset schedule—it does not stack additional allowance.

Ordinary Codex CLI sessions work out of the box. For the best Sessions feedback, connect your CLI sessions through a shared local Codex app-server: Codexometer can distinguish **INPUT NEEDED** from **APPROVAL NEEDED**, show command-approval details with controls matching Codex's supported offered choices, and use positively matched resolved-model events for more accurate pricing. Broader permission grants require confirmation by default; session-wide and persistent-prefix choices are clearly labelled. Without that setup, it falls back to local session signals and a cautious **CHECK SESSION** inactivity prompt, not a guessed approval alert. See the [recommended setup](https://github.com/merefield/codexometer#recommended-codex-cli-setup).

Use `--reset-warning-hours 24` to warn one day ahead, or `--reset-warning-hours 168` for a week (handy for testing known later expiries). The default is 72 hours; `0` disables expiry warnings while retaining the consumption-based reset button.

Expiry warnings are reminders to review, not instructions to reset immediately. Confirmation warns that unused allowance does not carry over or stack and that the weekly schedule changes. Missing or incomplete expiry information is explicitly flagged: no warning is not proof that nothing expires soon, and undisclosed credits may expire sooner.

Confirmed turn failures also get their own **ERRORS** category: **MODEL BUSY** for model-capacity failures, **MODEL UNAVAILABLE** for a missing model, **CAPACITY RESTRICTED** for policy-restricted capacity, or **TURN FAILED** with the observed explanation. Codex 0.172+ also distinguishes API key, project and organisation spend caps from ChatGPT quota. A goal stopped by an API spend cap does not restart when subscription quota recovers. Click the warning pill to inspect the session. Retrying errors stay **WORKING**; **INPUT NEEDED** means an actual blocking question, not merely a completed turn. The terminal and browser use the same failure detection, with no automatic retry or model switch. Working-command headings can also show elapsed/completed time when the shared server supplies valid timestamps.

Troubleshooting a gremlin? Opt into `--error-log ./error.log`, optionally with `--verbose`, in terminal or web mode. Bounded diagnostics capture actionable filesystem failures and safe operational context—not prompts, replies, credentials or raw API payloads. Paths can reveal project names, so review logs before sharing.

## An experimental browser companion

Prefer a browser window? `codexometer --web` offers an **experimental,
read-only by default** Quota, Sessions and Usage dashboard with the same retro spirit:
responsive gauges, live activity graphs and usage heatmaps. Pace
traces consumption against elapsed reset-window time, with a diagonal steady-use
reference, a marked starting point and gaps for failed observations.
Trace and trend controls let you inspect observed usage and its projection. Arrowed trends use the
whole-window average by default or an observed recent period; green means
projected usage stays within quota at reset, dark red means it exceeds it.
Sessions offers graph-only, split, wide and full-page
detail, with a compact totals strip for observed tokens, listed sessions and
separate active/working/approval/input/error/inferred-check counts. Linked-agent tokens are
already included, and stale observations are labelled. Select sessions with ↑/↓,
adjust detail with ←/→, or use the clickable controls.
Reply/activity text also has a Copy button in split, wide and full-page detail—even
while working and in read-only mode. It writes only to the browser's clipboard,
without enabling server actions or requesting clipboard-read access; browser denial
shows a manual-copy suggestion. The same bounded-observation limits apply.
Prominent attention links distinguish observed requests from inferred inactivity,
and commands are separated from the explanation when available. **Saved sessions**
opens a separate name search with Markdown previews in read-only mode. Add
`--web-control` to start or resume a conversation, or handle supported session
approvals, input questions and follow-ups from full-page detail. One-time
decisions and ordinary replies apply directly by default; broader changes retain
review and confirmation. The launch confirmation policy also applies to browser
controls. Writes require a connected shared app-server; local-only observations
remain best-effort viewing.

Your theme, tab, quota view and session layouts are remembered in the browser;
use a fixed `--web-port` to retain preferences across launches. Trails live only
until the server stops and represent quota-window observations, not individual
session usage. Try `codexometer --web --demo` with simulated data first.

Open the private, one-use pairing link printed in your terminal and keep that
process running. Everything is served from the local Go binary; no Node runtime
or hosted service is required. The browser interface is UK-English-only and does
not expose benchmarks, reset redemption or quota
API-EQ learning. The terminal remains the full session command centre.
For browser control, use a dedicated updated browser profile without extensions,
keep pairing links private, and check the target/command before confirming.
Never expose the server through tunnels or proxies; stop it to revoke access.
See the [browser setup and security notes](https://github.com/merefield/codexometer#experimental-browser-interface).

## Make it yours

Choose Hacker, Rust, Blue Steel, Ultraviolet, or Nightshade with `t`. UK English remains the default and retains the original presentation. Set `CODEXOMETER_LANG` to opt into Dutch (`nl`), German (`de`), French (`fr`), Italian (`it`), Spanish (`es`), Russian (`ru`), Japanese (`ja`), Simplified Chinese (`zh-Hans`), Swedish (`sv`), Norwegian Bokmål (`nb`, also `no`), Turkish (`tr`), Estonian (`et`), Finnish (`fi`), Brazilian Portuguese (`pt-BR`), European Portuguese (`pt-PT`), or Danish (`da`):

```sh
CODEXOMETER_LANG=fr codexometer
CODEXOMETER_LANG=ja codexometer --demo
CODEXOMETER_LANG=fi codexometer
CODEXOMETER_LANG=pt-BR codexometer
CODEXOMETER_LANG=pt-PT codexometer
CODEXOMETER_LANG=da codexometer --demo
```

On PowerShell, use `$env:CODEXOMETER_LANG = 'fr'` before launching. Retain the setting in your shell profile or Windows user environment; restart Codexometer after changing it. Set `en-GB` or remove the variable to restore English. Bare `pt` selects Brazilian Portuguese; `pt-PT` selects European Portuguese with regional wording, number formatting and plural rules. `pt-AO` and `pt-MZ` match European Portuguese; `da-DK` selects Danish. Translations are embedded in the binary; existing hotkeys, model names, and benchmark prompts stay unchanged. Native-language corrections are welcome.

## Benchmarking

The Benchmark tab is a scoped runner with live, inspectable run details.

The built-in coding challenges return Starlark functions, evaluated in a restricted interpreter against fixed edge cases and reproducibly generated tests. PASS/FAIL comes from those checks, not another LLM judging the answer. Harder challenges include dependency scheduling, version resolution, and event processing.

The always-available benchmark catalogue is divided into:

- **Codexometer Core** — easy and moderate deterministic coding tasks; and
- **Codexometer Extended** — harder deterministic tasks.

Open **Scope** to select individual tasks, models, and reasoning levels. Compatibility cues show which efforts each model supports, while bulk controls make it easy to check or clear a complete group. **Run Scope** executes the selected intersections; **Run All** runs the active suite’s complete catalogue across every compatible model and reasoning level. Launch controls show the planned work before you commit; broad launches require confirmation by default, and strict mode also reviews individual built-in trials.

Each trial appears in the result matrix as soon as it starts and remains clickable while in progress. The detail view includes:

- the benchmark prompt and safe context supplied to the model;
- model responses and verifier results;
- live progress, elapsed time, tokens, and API-equivalent cost;
- tool requests and responses where the benchmark uses them;
- move and state transitions for interactive games; and
- a complete copy-to-clipboard action for sharing or further analysis.

The result matrix itself can also be copied as a clean Markdown table containing its headings and every result row, without the interactive controls. You can enter and leave a live detail view without interrupting the run, navigate long transcripts with the keyboard, and stop an active suite while retaining completed work and the captured incomplete result.

Filter passed/failed results, click column headings to sort, or switch instantly between cost-, speed-, and balanced ranking weights. Deterministic-suite rankings prioritise correctness before measured efficiency. DigBench uses the same controls for a separate observed-run ranking, with the clear caveat that its server-assigned random seeds make individual attempts exploratory rather than controlled model comparisons.

## Optional DigBench integration

Codexometer also includes an experimental integration with [DigBench](https://digbench.ai/), or “Discovery in Games”. DigBench is a scientific-discovery benchmark of interactive games with undisclosed rules. Humans and AI agents receive the same states, available actions, and step budgets, and must discover each game’s mechanics through experimentation.

Supplying a `DIGBENCH_API_TOKEN` adds **DigBench** to the suite selector. Codexometer fetches the current game catalogue at launch rather than compiling a fixed list, so Scope can expose every game returned by DigBench alongside the model and reasoning controls.

The exact published `gpt-5.6-sol`/`high` condition is identified on both Scope controls; `xhigh` is marked as an enhanced, non-paper experiment. Each game receives a two-hour default allowance, with a different finite timeout available to headless runs. The model gets DigBench's task description and creative-mode metadata, a compact state-focused response after every action, and explicit guidance to inspect that response before choosing its next single move. The derived level score remains operator-facing, and Codexometer keeps the richer sanitized API exchange in the benchmark detail transcript.

Before a run, Codexometer shows the planned number of persisted remote sessions and asks for confirmation under the default policy. During each game, the result table reports live game and level progress. Its detail view documents the solving workflow as safe prompts and tool definitions followed by each tool request, tool response, move, authoritative state, and final response. Win detection comes from the remote DigBench state rather than from interpreting the model’s prose.

Without a DigBench token, the integration remains hidden and the normal Codexometer experience is unchanged. Tokens can be created from the [DigBench account page](https://digbench.ai/account/tokens).

Prefer a non-interactive run? `codexometer --digbench-game P-1` runs a named game headlessly. Exploratory runs default to `gpt-6.2-sol` at `high`; the paper comparison remains `gpt-5.6-sol` at `high`. Model, reasoning, and finite timeout options are documented in the README. This creates a persisted remote game session and consumes model usage just like the interactive runner.

## Privacy, authentication, and cost

Quota monitoring uses the prevailing Codex login. Sessions can show a bounded last-reply, activity, question, or approval preview beside each session. Excerpts remain in memory and do not trigger another model call; Cycle can hide them by choosing graph-only, and individual row controls can show them again. With a shared app-server, full detail lets you answer supported blocking questions or send a follow-up to an idle session; a selected wide inline row also offers follow-ups when space permits. Unsupported questions and approvals remain in Codex. Supported command decisions use clickable buttons or numbered shortcuts. One-time decisions are immediate by default; broader grants use a separately labelled confirmation with `C` or a click, and persistent-prefix rules are shown for review. The launch confirmation policy controls additional review steps. Approval controls belong to only the current target session.

Drafts stay in memory; submitted text becomes part of Codex's normal session history, and follow-up turns consume model usage. Sessions uses bounded task, reply, request and recent-history excerpts rather than collecting reasoning or unrestricted tool-output transcripts. Detailed tool-interaction capture is restricted to isolated benchmark turns created by Codexometer. Shared read receipts are saved by Codex; Codexometer does not write conversation previews to disk.

Benchmark transcripts are bounded and sanitized. Credentials, request headers, known runtime identifiers, temporary paths, terminal controls, Codex reasoning, and unrelated local session content are not retained in the detail view.

By default, benchmark model calls use the prevailing Codex login and quota. If you choose to benchmark with **Sign in with ChatGPT** subscription authentication, you remain responsible for the applicable terms and policies and do so at your own risk. Codexometer is a local client for user-triggered trials; it is not intended to re-serve or share one person’s subscription access.

For a clearer usage-based billing boundary, set `CODEXOMETER_BENCHMARK_API_KEY` to your own OpenAI API key. `OPENAI_API_KEY` is accepted as a fallback. The selected key is isolated in a benchmark-only Codex app-server and takes precedence for all benchmark model discovery and runs, while quota monitoring continues to use the prevailing login.

The DigBench token authorizes only the external game service. Codexometer removes it from the environment before spawning Codex and gives the model only session-scoped game tools. DigBench sessions are persisted remotely, and benchmark model calls consume either Codex subscription quota or usage-billed API tokens according to the authentication choice above.

## Where does it fit?

Codexometer works particularly well in:

- another Windows Terminal tab or split pane;
- a second Terminal or iTerm window on macOS;
- a tmux, Zellij, or other terminal-multiplexer pane; or
- an Ubuntu terminal beside the Codex CLI.

It is written in Go and builds as a standalone binary for macOS, Windows, and Linux.

## Install and upgrade

Already installed? Run `codexometer update --check` to compare versions or `codexometer update` to upgrade the copy you launched. Restart any open dashboards afterwards. If you have an older version without this command, run the installer below once more.

For a first install, the release installer downloads the pre-built binary for your platform, verifies the published SHA-256 checksum, confirms the release version, and installs it without requiring Go.

On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/merefield/codexometer/main/install-release.sh | sh
```

The default destination is `/usr/local/bin`. For a user-local installation, set `CODEXOMETER_BIN_DIR="$HOME/.local/bin"` when running the installer. Keep your existing installation directory when upgrading and ensure it is on `PATH`.

On Windows, paste this into built-in Windows PowerShell 5.1 or PowerShell 7. It launches the installer in a separate Windows PowerShell process:

```powershell
$installer = Join-Path ([IO.Path]::GetTempPath()) "install-codexometer.ps1"
Invoke-WebRequest -UseBasicParsing https://raw.githubusercontent.com/merefield/codexometer/main/install-release.ps1 -OutFile $installer -ErrorAction Stop
powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer
Remove-Item $installer
```

The execution-policy override applies only to the installer child process, leaving your current shell's policy and persistent machine/user settings unchanged. `-NoProfile` avoids custom profiles; `-UseBasicParsing` avoids Windows PowerShell 5.1's web-content parsing and associated security prompt. Organisational Group Policy, application-control rules and antivirus protections still apply. Inspect the downloaded script before running it if required by your security policy.

Quit the running dashboard and re-run the relevant installer to upgrade or reinstall Codexometer, then check `codexometer --version`. It replaces the executable only after the downloaded artifact passes its checksum and version checks. Windows defaults to `%LOCALAPPDATA%\Programs\codexometer\bin`; add that to `PATH` if needed. macOS builds require macOS 13 (Ventura) or later. Developers who prefer to build from source can use `go install github.com/merefield/codexometer@latest` with Go 1.27.5 or later, ensuring `GOBIN` (or the default Go bin directory) is on `PATH`.

Full installation, authentication, privacy, monitoring, and benchmarking guidance is available in the [README](https://github.com/merefield/codexometer#readme).

**GitHub:** https://github.com/merefield/codexometer

If you enjoy it, please give the project a ⭐ on GitHub!
