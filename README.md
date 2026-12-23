> [!NOTE]
> We don’t accept pull requests. To report a problem or request a feature, please [open a GitHub issue](https://github.com/merefield/codexometer/issues/new).

# Codexometer

[![Version](https://img.shields.io/github/v/tag/merefield/codexometer?sort=semver&label=version)](https://github.com/merefield/codexometer/tags)
[![CI](https://github.com/merefield/codexometer/actions/workflows/ci.yml/badge.svg)](https://github.com/merefield/codexometer/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/merefield/codexometer)](go.mod)
[![License](https://img.shields.io/github/license/merefield/codexometer)](LICENSE)

Codexometer is a retro terminal dashboard and **session command centre** for
[Codex](https://github.com/openai/codex). Keep it open beside your working
sessions to follow their activity, see which need attention, and keep quota
and reset timing visible without repeatedly opening `/status`.

The **Sessions** tab brings your sessions into one place: read their latest context,
compare token activity, and—with the [shared local app-server setup](#recommended-codex-cli-setup)—
answer supported questions, review and confirm command approvals, and send
follow-ups to idle sessions. Quota views, account usage history and optional
model benchmarks round out the dashboard. Ordinary CLI sessions retain
best-effort local monitoring; interactive controls require live server support.

![Codexometer Sessions in Hacker: three named sessions with a live plan step, a pending approval, a completed reply and token graphs](assets/screenshots/sessions.png)

_Your sessions, mission control. Real terminal rendering with synthetic demonstration data;
all README screenshots are refreshed for each release. [Screenshot workflow](tools/screenshots/README.md)._

Codexometer refreshes quota once a minute by default. Passive quota monitoring
and the Usage history tab are read-only and do not start model turns. Sessions
previews are passive too; explicitly sending a follow-up starts a Codex turn
and consumes model usage. Redeeming
a banked quota reset is an explicit, separately confirmed action. Benchmark
runs also require an explicit action and consume Codex quota or API-billed tokens,
depending on the selected authentication.

The four primary tabs are **Quota**, **Sessions**, **Usage**, and **Benchmark**.
The interface supports mouse controls, keyboard navigation, five colour themes,
and [16 languages with 17 locale options](#language), with the original UK English presentation
unchanged by default.

An opt-in [experimental browser interface](#experimental-browser-interface)
provides read-only Quota, Sessions and Usage views with `codexometer --web`.
Add `--web-control` explicitly to enable supported session approvals, prompts
and configured quota-profile reviews from full-page session detail. Optional
`auto` quota policies also require write mode; other browser views remain read-only.
The terminal remains the default and the full-featured command centre.

## Why use it?

Codex already exposes quota information through `/status`, but that view lives
inside the session you are using. Codexometer adds a companion display and a
single place to check on several sessions—then respond to the selected session
without searching through terminal tabs when live interaction is available:

```text
┌──────────────────────────────┬──────────────────────────┐
│ Codex session                │ Codexometer              │
│                              │                          │
│ Editing, reviewing, coding   │ 5-hour window      62%   │
│                              │ Weekly window      37%   │
│ No need to interrupt work    │ Next reset     02:17:00  │
└──────────────────────────────┴──────────────────────────┘
```

It works particularly well in:

- another Windows Terminal tab or split pane;
- a second Terminal/iTerm window on macOS;
- a tmux, Zellij, or terminal-multiplexer pane;
- an Ubuntu terminal beside the Codex CLI.

## Language

UK English (`en-GB`) is the default. Its existing labels, numbers, spacing,
hotkeys and layouts are preserved; this feature does not redesign the English UI.
To select another interface language, set `CODEXOMETER_LANG` before starting:

| Language | Code |
| --- | --- |
| English (UK) | `en-GB` |
| Dutch | `nl` |
| German | `de` |
| French | `fr` |
| Italian | `it` |
| Spanish | `es` |
| Russian | `ru` |
| Japanese | `ja` |
| Chinese (Simplified) | `zh-Hans` |
| Swedish | `sv` |
| Norwegian (Bokmål) | `nb` |
| Turkish | `tr` |
| Estonian | `et` |
| Finnish | `fi` |
| Portuguese (Brazil) | `pt-BR` |
| Portuguese (Portugal) | `pt-PT` |
| Danish | `da` |

Codes use BCP 47 language tags. Regional variants such as `de-DE`, `fr-CA`,
`ja-JP`, `zh-CN`, `sv-SE`, `nb-NO`, `tr-TR`, `et-EE` and `fi-FI` match the
corresponding supported language. `no` and `no-NO` also select Norwegian Bokmål.
Bare `pt` selects Brazilian Portuguese (`pt-BR`). Use `pt-PT` for European
Portuguese, with its own wording, number formatting and plural rules.
Regional tags such as `pt-AO` and `pt-MZ` match the European catalogue.
`da-DK` and other Danish variants select Danish.
Other English variants use the existing UK English presentation. An unset, invalid or
unsupported code falls back to UK English. `LANG` and `LC_ALL` are deliberately
not used to choose the UI language: the default stays English unless you opt in.

Try a language for one launch:

```sh
CODEXOMETER_LANG=fr codexometer
CODEXOMETER_LANG=ja codexometer --demo
CODEXOMETER_LANG=sv codexometer
CODEXOMETER_LANG=nb codexometer --demo
CODEXOMETER_LANG=pt-BR codexometer
CODEXOMETER_LANG=pt-PT codexometer
CODEXOMETER_LANG=da codexometer --demo
```

### Retain the language setting

The recommended persistent configuration is a user environment variable. No
extra Codexometer config file or language pack is needed, and upgrades retain
your choice. Codexometer does not edit your shell profile or persist an override
from a one-off launch.

**Bash / Zsh (Linux and macOS):** add the following line to `~/.bashrc` or
`~/.zshrc`, then open a new terminal:

```sh
export CODEXOMETER_LANG=de
```

**Fish:** `set -Ux CODEXOMETER_LANG de`

**Windows PowerShell:** set a user environment variable for future terminals,
and optionally set it in the current session too:

```powershell
[Environment]::SetEnvironmentVariable('CODEXOMETER_LANG', 'de', 'User')
$env:CODEXOMETER_LANG = 'de'
```

**Windows cmd:** use `setx CODEXOMETER_LANG de` for future terminals and
`set CODEXOMETER_LANG=de` for the current terminal. Restart Windows Terminal
if an existing terminal process still supplies the old environment. WSL has
its own shell environment: configure it using the Linux instructions.

Set `en-GB` explicitly (or remove the variable) to restore English. Language is
selected at startup, so restart Codexometer after changing it.

### Translation boundaries and maintenance

The interface uses Go's `golang.org/x/text/language`, `message`, `catalog` and
CLDR plural rules, with JSON catalogues embedded using `go:embed`. The compiled
binary remains standalone and does not download translations. Text is translated
before measuring terminal-cell widths, so translated buttons share their layout
with mouse hit targets. Existing keyboard shortcuts remain unchanged; compact
tab/button abbreviations may retain Latin letters to keep those keys recognisable.

Localisation covers the dashboard's navigation, controls, labels and status
messages. Product/model/theme names, protocol IDs, CLI flag names and technical
units are not renamed. Benchmark challenges, verifier rules and model transcripts
are not translated: changing prompts could bias benchmark comparisons. Raw
backend/diagnostic messages and messages without a translation remain in English.
Compact API-EQ restart-reason codes (such as `ACCOUNT`, `RESET` and `REBASED`)
also remain consistently English; estimate labels and full confidence labels are
translated, while compact confidence codes remain `L`/`M`.
API-equivalent amounts remain USD, regardless of language. These are initial
translations; native-language corrections are welcome.
Non-English history views use unambiguous ISO dates; the established English
date formatting, wording, colours and spacing are unchanged. CLI help and
diagnostic output retain English in this initial localisation pass.

To maintain translations, edit `internal/i18n/locales/<code>.json`. Keys are the
original English messages; preserve formatting placeholders and parenthesised
hotkeys. New presentation strings should use `i18n.Text` (literal text) or
`i18n.Format` (formatted messages) before layout. Quota-window plural forms live
in `units.json`. The tests check catalogue parity, placeholder/hotkey integrity,
language matching, cross-language layouts and click targets, and an English
rendering snapshot covering every theme, view and terminal size. The snapshot
includes the explicit backgrounds used for consistent terminal rendering.

## What it shows

- Every rate-limit bucket and window returned by the current Codex account,
  plus the effective monthly credit limit when supplied.
- Used and free percentages for each window.
- The duration of each window, such as five hours or one week.
- A live countdown and local clock time for each reset.
- On every Quota view, a separate reset-cycle gauge comparing elapsed window time
  with quota consumed. It uses the same active colour as its quota meter.
- A learned, Fast-aware API-equivalent estimate for primary Codex windows of both
  quota consumed and inferred 100% capacity, including a range, sample count,
  and deliberately conservative confidence level.
- The current ChatGPT plan when Codex supplies it.
- Spend-control hard stops and available account-credit balance when supplied.
- Available earned reset credits when present.
- Online, refreshing, stale-data, and error states, with the limiting window
  named in warning states and a celebratory fresh-reset signal at 0% usage.
- A countdown to the next automatic refresh.
- Confirmed redemption of available banked quota resets, normally offered only
  when a displayed window is at least 80% consumed (configurable), or a known
  available reset expires in less than 72 hours (configurable). A dedicated Quota → Resets view
  remains accessible below the usage threshold.
- Account token history in a daily activity grid, weekly bars, or a cumulative
  graph, with a 6/12-month range and lifetime, peak-day, and streak summaries
  when supplied. This server-side history can lag live local telemetry.
- An always-on Sessions view that measures local token activity while Codexometer
  is running, with a Zero button for establishing a fresh baseline. Zero affects
  only the local measurement interval and does not use a quota-reset token.
  Each independent local root session gets its own metrics and 30-second graph;
  explicitly linked spawned agents are included with their root.
  Terminal session telemetry boxes keep their proportional width on narrow
  screens but cap at 40 columns, leaving extra width for detail and graphs.
- Dismissible session rows that automatically return on fresh activity,
  without closing or modifying the underlying Codex session.
- Highlighted per-session attention badges. A shared Codex app-server supplies
  exact `INPUT NEEDED` and `APPROVAL NEEDED` states. Without it, a completed
  open turn is `TURN COMPLETE`, not a request for input; an otherwise active
  session with no
  rollout activity for three minutes is cautiously labelled `CHECK SESSION`.
  For a root with linked agents, fresh activity from any member suppresses that
  uncertain fallback; definite input or approval signals still propagate from
  the member that raised them.
- Terminal approval pills show one parent-session entry, with `×N` only when
  multiple live approval requests are pending across the parent and its linked
  agents. The oldest pending approval is presented first. Approval pills prefer
  larger backlogs, breaking ties by oldest request. Reordering settles for five
  seconds and waits while a pill is hovered or an approval is being confirmed;
  resolved entries disappear promptly. Counts describe observed live requests,
  not an inferred number of waiting agents; local-only observation cannot
  provide a complete pending count.
  Each thread retains at most 16 request contexts. If that limit is exceeded,
  a `+` after the approval label/count means the count is a lower bound and
  additional approvals may require handling in Codex. The marker remains
  conservative until the turn ends or the connection resets; it does not
  claim the unretained requests have been resolved. Queue age is first-seen
  time and does not change when an existing request is replayed.
- An opt-in deterministic coding benchmark comparing a selectable scope of
  visible Codex models and supported reasoning efforts by correctness, elapsed
  time, token use, and estimated standard API-equivalent cost. The current trial appears immediately
  as an `IN PROGRESS` row; select or click any row to inspect its benchmark-only
  prompt, structured response, verifier outcome, and telemetry.

Codexometer does not assume that every account has the same windows. Some
accounts expose a shorter rolling window and a weekly window; plans and backend
configuration can differ. The UI renders whatever the current Codex account
actually returns.

## Requirements

- The `codex` CLI installed and available on `PATH`.
- A current ChatGPT login in Codex.
- A modern terminal with ANSI color and Unicode support.
- On macOS, version 13 (Ventura) or later for builds using Go 1.27.
  The v0.19.0 release was built with Go 1.26.6; this newer minimum applies
  to subsequent Go 1.27-based builds.

Go is required only when installing from source. A compiled Codexometer binary
does not require a Go runtime.

## Install

The release installer downloads the pre-built binary for the current operating
system and architecture, verifies its published SHA-256 checksum, confirms the
binary reports the requested version, and then installs it. Go is not required.

On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/merefield/codexometer/main/install-release.sh | sh
```

The default destination is `/usr/local/bin`; the installer uses `sudo` only
when that directory is not writable. To install without elevation:

```sh
curl -fsSL https://raw.githubusercontent.com/merefield/codexometer/main/install-release.sh | \
  CODEXOMETER_BIN_DIR="$HOME/.local/bin" sh
```

To install a specific release, replace `vX.Y.Z` with its tag and add
`CODEXOMETER_VERSION=vX.Y.Z` beside the bin-directory setting, or download the
script and pass `--version vX.Y.Z`.

On Windows, download and run the PowerShell installer using either built-in
Windows PowerShell 5.1 (`powershell`) or PowerShell 7 (`pwsh`). There is no need
to upgrade PowerShell to install Codexometer. To check your shell version, run
`$PSVersionTable`.

The example below launches the installer in a separate built-in Windows
PowerShell process. It can be pasted into either Windows PowerShell 5.1 or
PowerShell 7 on Windows.

```powershell
$installer = Join-Path ([IO.Path]::GetTempPath()) "install-codexometer.ps1"
Invoke-WebRequest -UseBasicParsing https://raw.githubusercontent.com/merefield/codexometer/main/install-release.ps1 -OutFile $installer -ErrorAction Stop
powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer
Remove-Item $installer
```

The execution-policy override applies only to the installer child process; it
does not change your current shell's policy or the persistent machine/user
settings. `-NoProfile` avoids custom profile interference, and
`-UseBasicParsing` avoids Windows PowerShell 5.1's web-content parsing and its
associated security prompt. This does not bypass organisational Group Policy,
application-control rules or antivirus protections. Inspect the downloaded
script before running it if required by your security policy.

It installs into `%LOCALAPPDATA%\Programs\codexometer\bin` by default. Override
that with `CODEXOMETER_BIN_DIR` or `-BinDir`; use `-Version vX.Y.Z` to select a
release. Both installers print a reminder if the destination is not already on
`PATH`. Re-running the same command safely upgrades or reinstalls Codexometer.

The installer scripts are ordinary text files in this repository and can be
downloaded and inspected before execution.

### Update an existing installation

```sh
codexometer update --check   # show the installed and latest stable versions only
codexometer update           # upgrade the copy you ran
```

Older releases without this command need one more upgrade using their original
installer. After an update, restart any open dashboards and check
`codexometer --version`. Codexometer never checks for updates on normal startup.
Neither command needs a Codex login or uses your Codex quota.

The command checks the latest stable GitHub release and skips reinstalls and
downgrades. It follows symlinks to the actual executable and keeps its directory
and filename, even if you have several copies on `PATH`.

- **Release downloads:** runs the existing installer embedded in the binary,
  pinned to the selected tag. The installer checks the downloaded archive's
  SHA-256 and the new executable's version. Installer mirror and destination
  overrides are ignored. On macOS and Linux this may prompt for `sudo` when
  the directory is protected. Windows uses a separate Windows PowerShell
  process with the same process-only execution policy as above.
- **Tagged `go install` builds:** uses `go install` for the exact release tag in a
  temporary directory, verifies the version and replaces the original. This
  requires a working Go toolchain and a writable installation directory. An
  ephemeral `go run` copy is reported as a local build and is never replaced.
- **Local builds and recognised package-manager locations:** reports the
  available version and leaves the executable alone. Rebuild your checkout
  or use the package manager that installed it.

### Install from source

Developers with a current Go toolchain can build and install from source:

```sh
go install github.com/merefield/codexometer@latest
```

`go install` builds locally and places the executable in `GOBIN`, or in the
`bin` directory under `GOPATH` when `GOBIN` is empty. That directory must be on
`PATH`.

To build the current checkout:

```sh
git clone https://github.com/merefield/codexometer.git
cd codexometer
make build
```

Use `go build -trimpath -o codexometer .` directly if Make is unavailable; on
Windows, use `-o codexometer.exe`. Confirm any installation with:

```sh
codexometer --version
```

## Quick start

Start the dashboard:

```sh
codexometer
```

Confirm that Codexometer can use the prevailing Codex login without opening
the interface:

```sh
codexometer --check-auth
```

Preview all UI features using simulated quota data:

```sh
codexometer --demo
```

## Recommended Codex CLI setup

Codexometer works with an ordinary Codex CLI process, but connecting your CLI
sessions through one shared app-server unlocks its most accurate live
telemetry on macOS, Linux, and WSL:

- **Definite attention states** — Sessions can distinguish `INPUT NEEDED` from
  `APPROVAL NEEDED` using live per-thread status instead of eventually showing
  the cautious `CHECK SESSION` inactivity fallback.
- **Command approval details and controls** — supported live requests show the
  command, directory and reason in the Sessions tab's full detail page, with
  buttons matching Codex's offered decisions, with confirmation for broader grants. Incomplete or
  unsupported requests still need answering in Codex.
- **Resolved-model API equivalents** — live model-reroute and response-usage
  events let Codexometer price a positively matched call using the model that
  actually served it, rather than relying only on the requested model saved in
  the rollout.
- **Better multi-session visibility** — every connected CLI tab or pane remains
  a separate session while sharing the same accurate status source;
  explicitly linked subagents are still folded into their root session.
- **Start, resume and inspect sessions** — open a blank draft or search saved
  conversations on a shared Codex **0.170.0+** app-server signed in to ChatGPT.
  Inspect linked-agent transcripts and background terminals when the connected
  server supplies them. Browser start and resume need opt-in write mode.
- **No extra Codexometer authentication** — the server, CLI clients, and
  Codexometer continue to use the prevailing Codex login under the same
  `CODEX_HOME`.
- **Safe degradation** — sessions not connected to the server continue to use
  all core quota features with requested-model pricing, rollout lifecycle
  signals, and writer-lock attention detection.

Set up the recommended arrangement as follows.

1. Confirm that the current Codex CLI and Codexometer see the same
   login and `CODEX_HOME`:

   ```sh
   codex --version
   codexometer --check-auth
   ```

2. Choose **one** way to start the shared server. Both use the default Unix
   socket that Codexometer detects; do not run both against that socket.

   **Option A: use your existing installation (no reinstall).** In a dedicated
   terminal, run:

   ```sh
   codex app-server --listen unix://
   ```

   Leave that terminal and server running while using connected sessions.
   This runs in the foreground; it does not need the managed standalone install.

   **Option B: managed background daemon.** This requires the installer-managed
   standalone binary at `$CODEX_HOME/packages/standalone/current/codex`
   (normally `~/.codex/packages/standalone/current/codex`). An npm, Homebrew or
   manually built executable alone does not satisfy that requirement. If you
   want this option, install the managed binary first:

   ```sh
   curl -fsSL https://chatgpt.com/codex/install.sh | sh
   ```

   Then start the daemon and confirm that it is ready:

   ```sh
   codex app-server daemon start
   codex app-server daemon version
   ```

   If you see **managed standalone Codex install not found**, either complete
   that installation or use Option A instead.

3. Launch each working Codex CLI terminal against the server's default Unix
   control socket:

   ```sh
   codex --remote unix://
   ```

   Run this client command separately in every terminal tab or pane that
   Codexometer should monitor through the shared server. Use `/resume` inside
   each connected CLI to reopen an existing conversation.

   Starting the server does not interrupt or migrate existing ordinary CLI
   sessions. To move a conversation, let its current task finish, exit that
   ordinary CLI, then resume it through the connected client. Avoid opening
   the same conversation in both modes at once. Unmigrated sessions remain
   available to Codexometer through local observation, without live approvals.

4. Start Codexometer in an adjacent window or split pane before beginning work
   that you want attributed:

   ```sh
   codexometer
   ```

   Starting it first matters because transient model-reroute events cannot be
   reconstructed after the fact. No additional Codexometer option is required;
   it automatically probes the same default socket under `CODEX_HOME`.

   Codexometer offers Codex's `zstd-stream-v1` WebSocket compression on that
   connection. Compression is used only when the server acknowledges it;
   older servers and servers with compression disabled continue using JSON
   text. Encoder/decoder history is reset on every connection, with bounded
   messages and strict compressed-message framing. No server setting is changed.

   If the latest Codexometer build is already running, leave it open: it retries
   the connection and discovers newly connected sessions automatically. Allow
   a refresh cycle. Restart it if you have replaced its binary or changed its
   `CODEX_HOME`. A context detail marked **LIVE** came from the shared server;
   **LOCAL** means that excerpt came from rollout logs, which do not persist
   the live approval-request events. An older local excerpt can remain until
   new live context arrives.

5. Leave Codexometer running while you work. Session monitoring starts automatically;
   use Zero when you want a fresh measured interval, and keep unrelated Codex
   activity quiet while running Benchmarks if you want the cleanest comparisons.

Codexometer subscribes only to thread IDs that are already loaded by the
shared server; it does not load unrelated historical sessions.

For Option B, manage or stop the daemon with:

```sh
codex app-server daemon restart
codex app-server daemon stop
```

For Option A, stop the foreground server with `Ctrl+C` in its dedicated
terminal. Stopping or restarting either server disconnects its clients and
can interrupt their work; finish active tasks first.

The managed daemon lifecycle is currently experimental, Unix-only, and expects
the standalone Codex installation. Native Windows and other ordinary CLI
sessions remain fully usable through the fallback described above. The
app-server also supports a local WebSocket listener, including on Windows:

```sh
codex app-server --listen ws://127.0.0.1:4500
codex --remote ws://127.0.0.1:4500
```

Plain WebSockets should be used only on localhost or through an SSH tunnel.
Codexometer currently auto-detects only the default Unix control socket, so
WebSocket-connected sessions use its fallback attention detection for now. See
the official [Codex app-server documentation](https://developers.openai.com/codex/app-server)
for custom socket paths, secure remote connections, and authentication.

## Authentication and privacy

Codexometer starts `codex app-server` as a short-lived child process and asks
its account API for the current rate limits and account identity. The identity
is immediately reduced to the process-local fingerprint described below. The
child inherits the prevailing environment, including `CODEX_HOME`, so it uses
the same ChatGPT account and credential-refresh behavior as the installed Codex
CLI.

Codexometer deliberately does not:

- read or copy Codex credential/token files;
- implement a separate OAuth flow;
- store access or refresh tokens;
- send Codex credentials to another service;
- invoke a model merely to discover quota information.

Optional Usage breakdowns use an access token exported in memory by the local
Codex app-server (`getAuthStatus`), solely for authenticated, read-only requests
to OpenAI's fixed `https://chatgpt.com/backend-api/wham/usage/` endpoints. The
token is never written to disk, logged, or sent to the browser.
Redirects are refused, responses are bounded, and account/workspace identity is
checked before and after fetching. Unsupported credential types (including
non-exportable and FedRAMP credentials) fall back to the established token
history. Codex still owns login and token refresh; no separate OAuth flow is added.

Sessions and the observed quota estimator additionally read locally persisted
Codex rollout files under `$CODEX_HOME/sessions` (normally
`~/.codex/sessions`). They decode `token_count` totals, each last response's
input/cache/cache-write/output counts, requested model name, reasoning effort,
requested service tier, timestamps, and
content-free turn timing,
plus the minimum session metadata needed for grouping: thread ID, parent thread
ID, source classification, working directory, and the inherited-history
boundary. It also reads lifecycle event names and blocking flags to identify an
explicit unresolved input or approval request. To distinguish an open CLI
waiting at its prompt from a closed historical session, it inspects the lock
state—not the contents—of Codex's per-thread writer lock. Sessions also extracts
bounded assistant replies/commentary, input questions and choices, approval
reasons, and command descriptions for its session-context previews. Excerpts
stay in process memory, never in preferences or a summarisation service. User
prompts, reasoning and arbitrary tool results are not retained by that reader.
Text may contain sensitive material the assistant already displayed: terminal
sanitisation is not secret redaction. Press `h` in Sessions to hide previews and
close the detail view; this saved preference controls display, not collection.

Benchmark turns explicitly started by Codexometer have separate content capture.
Their Codexometer-authored policy and prompt, visible
structured response, and—only for DigBench—sanitized game-tool requests and
responses are kept in bounded process memory for the Benchmark run detail view.
Reasoning events, platform instructions, credentials, request headers,
temporary paths, local scratch-work commands, and internal thread, turn, call,
or response IDs are not captured.

When the managed shared daemon is available, Codexometer also keeps a local
app-server subscription for already-loaded thread IDs. From that stream it
retains runtime flags, model-reroute/token-usage correlations, and bounded
context from assistant messages and input/approval requests. Resolved requests
and new turns clear stale pending context. Observation alone never starts a turn
or answers a question. Explicit actions in Sessions can submit follow-up turns
to idle sessions, answer supported blocking questions, and send selected command
decisions (with confirmation for broader permission grants). Drafts stay in memory;
submitted text enters Codex's normal session history and follow-ups consume
model usage. Nothing is sent automatically; see the Sessions controls below.
Without a shared daemon, previews use
available local rollout text rather than fetching full thread histories.
Missing request details are left unavailable; there is no extra model call.

If you use a nonstandard Codex executable, pass it explicitly:

```sh
codexometer --codex /path/to/codex
```

## Controls

| Key | Action |
| --- | --- |
| `t` | Cycle color themes |
| `Tab` | Select the next top-level tab: Quota, Sessions, Usage, or Benchmark |
| `Shift+Tab` | Select the previous top-level tab |
| `r` | Open Resume from the Sessions list; refresh account history in Usage or quota data on other tabs |
| `v` | Cycle views within Quota or Usage |
| `z` | Zero the Sessions baseline |
| `s` | Open Benchmark Scope (Benchmark view only) |
| `o` | Close All session rows; strict confirmation mode adds a second press, with `Esc` to cancel |
| `k` | Clear the matching Check* session rows; strict confirmation mode adds a second press |
| `g` | Cycle available trend periods in Quota → Pace |
| `h` | Toggle the trace in Quota → Pace |
| `y` | Cycle all listed Sessions rows: first match the most detailed row, then graph → split → wide → graph; never opens full detail |
| `Left` / `Right` | In Sessions, highlight attention pills or cycle status filters when that header area has focus; otherwise less / more detail for the selected session: graph ↔ split ↔ wide ↔ full screen; stops at either end |
| `b` | Run the selected benchmark scope (Benchmark view only) |
| `a` | Run All benchmarks; confirmation follows the selected policy (Benchmark view only) |
| `x` | Dismiss the selected Sessions row; close Benchmark detail/Scope, or stop an active suite and retain its incomplete trial |
| `d` | Select Daily in Usage, or close the Benchmark Scope screen |
| `6` / `1` | Select 6/12 months of Usage history |
| `[` / `]` | Select the previous or next benchmark suite |
| `Left` / `Right` | Page Usage history, or select the previous or next benchmark suite |
| `f` | Show all, passed, or failed benchmark results |
| `w` | Select Weekly in Usage, or cycle Cost, Balanced, and Speed benchmark ranking weights |
| `Up` / `Down` | Select a session row or scroll full detail. Up beyond the first row/top of detail moves through visible attention pills to summary filters; Down retraces that path. Select a Benchmark row or scroll its open detail. Focused editors retain their own arrows |
| `Enter` / `Space` | Open a selected Benchmark result, or toggle a Scope checkbox; in Sessions, Enter opens a keyboard-highlighted attention pill. Otherwise in full detail, Enter focuses an available reply editor or submits its text |
| `c` | Copy an eligible Sessions reply while its detail is shown, confirm an armed approval or strict action review, select Cumulative in Usage, or copy the Benchmark matrix/open run detail; types normally in a focused editor |
| `l` | Clear accumulated Benchmark results while no suite is running |
| `Page Up` / `Page Down` | Page Usage history, session rows, or Benchmark results; scroll Sessions full detail / Benchmark detail (outside a focused editor) |
| `q` | Quit |
| `Esc` | Step back one Sessions context level, cancel quota-reset confirmation/dismiss its notice, return from Benchmark detail or Scope; otherwise quit |
| `Ctrl+C` | Quit |

The responsive top rail below the account status selects Quota, Sessions, Usage, or
Benchmark by mouse, `Tab`, or `Shift+Tab`. Quota adds a second rail for Bars,
Pace, Pie, Fuel Tank, and Resets; select these with the mouse or cycle them
with `v`. Codexometer remembers the selected Quota view when you leave
and return. Both rails condense automatically as the terminal narrows.
The footer presents the remaining actions as clickable buttons, including View
only while Quota is active. Move the pointer over a tab or button to highlight
it, or click it to activate it. Controls pulse briefly when activated by mouse
or keyboard. The keyboard assignments remain available in terminals without
mouse support. Theme and tab changes are immediate and do not trigger a network
refresh. Theme, Quota view, benchmark result filter, and benchmark ranking
weight are restored on the next launch.

Click the Codexometer title/logo to return directly to **Quota → Bars** (this
also becomes the remembered Quota view). The title has no external hyperlink.
The version number links to its release highlights
(development builds link to their base release; prerelease tags are preserved).
Use your terminal's hyperlink gesture (usually
Ctrl-click; some terminals use Cmd-click or a context menu). The version is
underlined on hover and uses a standard OSC 8 hyperlink; opening the version
link is handled by the terminal. Your terminal must support hyperlinks, including
when running over SSH or in WSL. Existing tab and button shortcuts are unchanged.

### Quota health signal

The top-right signal keeps `ONLINE` in the selected theme color while its dot
and quota-health label use fixed semantic colors. Warning labels identify the
meter responsible, for example `5 HOURS // WATCH`, `MONTHLY // NEAR`, or
`SPEND // EXHAUSTED`:

- green `RESET FRESH // GO!` — every returned meter currently reports 0% used;
- green `QUOTA CLEAR` — consumption is keeping pace with, or trailing, elapsed
  window time;
- blue `QUOTA WATCH` — the current average burn rate would exhaust at least one
  quota window before it resets;
- amber `LIMIT NEAR` — excess pace projects exhaustion within the first quarter
  of the time still remaining, or no more than 5% remains while over pace;
- red `QUOTA EXHAUSTED` — a window is at 100%, Codex explicitly reports its
  rate limit reached, or account spend control reports a hard stop.

Codexometer reports the worst state among all returned rolling windows and the
effective monthly credit limit. If reset timing or cycle duration is
unavailable, it conservatively falls back to remaining capacity: Watch at 20%
and Near at 5%. The monthly limit supplies a reset time but no cycle start, so
Codexometer never invents monthly elapsed progress. Scanning and stale-signal
states take precedence while quota health cannot be evaluated reliably.

For each window with valid duration and reset data, Codexometer calculates:

- `U`, the used quota fraction (`usedPercent / 100`);
- `E`, the elapsed window fraction, using `reset time - window duration` as the
  window start;
- remaining quota `1 - U` and remaining time `1 - E`;
- projected time to exhaustion, as a fraction of the complete window:
  `E × (1 - U) / U`.

It then applies these rules in severity order:

1. **Exhausted** if `usedPercent` is 100, Codex explicitly reports that a rate
   limit has been reached, or `spendControlReached` is true.
2. **Fresh** if every returned used percentage is zero.
3. **Clear** if `U <= E`: quota consumption is no further advanced than the
   reset cycle.
4. **Limit Near** when over pace and either no more than 5% quota remains, or
   projected exhaustion is within the first 25% of the time remaining to reset.
5. **Watch** for every other over-pace window (`U > E`).

This means 10% remaining can correctly stay Clear when less than 10% of the
window remains: quota is low, but reset is closer than exhaustion at the
observed average pace. Conversely, a window with plenty remaining can reach
Watch or Limit Near if it is being consumed very early and projects exhaustion
well before reset. Percentages are clamped to 0–100 before classification. If
duration or reset data is missing or invalid, pace cannot be calculated, so the
fallback is Clear above 20% remaining, Watch at 20% or less, Limit Near at 5%
or less, and Exhausted at 0%.

### Observed quota API equivalent

Every Quota presentation also learns an **observed API-equivalent**, including
the requested Fast-mode premium where supported,
for the primary `codex` rate-limit windows. Additional/model-specific limits
show `LIMIT ATTRIBUTION UNKNOWN`, because the rate-limit API does not say which
local model calls consumed those buckets. The primary windows show two estimates:

- `SPEND` / `NOW` — the inferred API-equivalent value of the percentage
  consumed in the current window;
- `100%` / `FULL` — the inferred API-equivalent value represented by an entire
  window under the workload Codexometer observed.

These figures are not an account balance, subscription valuation, token
allowance, invoice, or claim about OpenAI's private quota formula. They answer a
narrower question: “At published API text-token prices, roughly what
would this observed mix of model work cost when mapped onto the movement in my
quota meter?”

#### Service tiers and pricing uncertainty

Codexometer prices each newly observed response separately. Standard token cost
and the signed requested-tier adjustment are maintained independently; quota learning uses
their sum. For example, $1 at standard prices plus a $1 Fast premium over **5
percentage points** of quota movement implies roughly **$40 per 100%**, compared
with **$20 at standard prices**. It never multiplies the observed quota percentage
or applies today's `/fast` setting retroactively.

- `TIER*` means the estimate includes a **requested**, not billing-confirmed,
  tier adjustment (a premium for Fast/Ultrafast or a discount for Flex). The current Codex sources expose persisted
  `thread_settings_applied` settings, but neither local token events nor the
  shared app-server's response-usage notifications expose the actual billed tier.
  Settings are kept per session and captured for each turn; an in-flight turn
  retains its original setting when the next turn's settings change. Linked
  sub-agents keep their own attribution before their totals are combined.
- `STD?` means tier information was unavailable for some observations: those
  responses use explicitly qualified **standard-price estimates**. `TIER*?`
  means a mixture of requested Fast premiums and this unknown-tier fallback.
  Missing tier coverage caps confidence at `LOW`. Older Codex logs, inherited
  child histories without an owned settings event, and subscription benchmark
  results may lack tier evidence. Once startup finds the latest model's chunk,
  it searches up to 4 MiB of older chunks for tier settings, keeping discovery
  responsive for large histories. Records after that context do not consume
  this budget; settings outside the lookback are also unknown until a new
  settings event is observed. No global configuration is used to guess it.
- When the line is wide enough, `STD 100%` retains the **standard-price midpoint
  comparison** for the same sample windows. Narrower layouts omit that comparison.
- A known default setting has no premium. An explicitly unsupported tier/model
  combination is unpriced and interrupts clean learning rather than silently
  applying an invented multiplier. Benchmark comparisons continue to use Standard rates.

See the [maintained pricing table](#interpreting-token-and-api-equivalent-figures)
for model-specific Fast, Ultrafast and Flex rates. Adjustments follow
per-response long-context and cache calculations; reasoning output is not
counted twice. For what speeds are available, see the
[Codex speed guidance](https://learn.chatgpt.com/docs/agent-configuration/speed),
and [API Fast-mode guide](https://developers.openai.com/api/docs/guides/fast-mode).

**This is still an estimate, not a bill.** A requested Fast response can be served
at standard tier, and the observed interfaces cannot confirm that downgrade.
ChatGPT's **plan-specific quota and credit rates** are not API-dollar
multipliers. Even with the Fast premium included, 100% can therefore
have a different equivalent value than a standard-only workload. Samples blend
the observed workload; changing model/tier mixtures can move the estimate while
new evidence accumulates. Future improvement: consume the actual response
`service_tier` if Codex exposes it with matching per-response token usage, then
prefer that evidence to requested settings.

Codexometer prefers Codex's durable **`token_usage_record`** entries for each
reported response, including usage that Codex persists for failed/incomplete
requests. Exact records are counted independently of cumulative
context counters, with bounded response-ID deduplication; inherited parent
records are excluded from a child's own usage. Startup establishes a historical
baseline without charging past responses, using a bounded 4 MiB tail scan.
An exact record switches that rollout to response accounting: subsequent
`token_count` snapshots remain context/attribution baselines and never create
another billable response. Older rollouts retain the legacy token-count reader. A replacement rollout for
an existing thread establishes a new baseline rather than charging copied
history again; session settings come from its newest observed rollout.

Compressed `.jsonl.zst` histories are streamed into bounded in-memory baselines;
no decompressed transcript copy is written to disk. Their decoded offsets and
recent response identities are retained. When Codex restores a plain rollout,
Codexometer verifies the entire historical prefix before consuming appended
responses. Rewritten histories establish a fresh baseline. Source and decoded
histories are each limited to 256 MiB per compressed file, with bounded decoder
windows and record buffers; unreadable or oversized histories report incomplete
coverage instead of silently qualifying quota-learning intervals.

Codex 0.164.0's experimental background compaction can consume tokens without
publishing the corresponding exact foreground response record. Codexometer
checks the loaded thread's effective `async_compaction` and `token_budget`
feature state through a read-only inventory. A potentially unobserved background
path pauses API-EQ quota learning, clears prior capacity estimates, and displays
an **INCOMPLETE COVERAGE** diagnostic in terminal/browser Quota. Child sessions
are checked separately. Known risks survive a daemon disconnect; a verified
recovery starts a fresh learning interval. Observed token/cost totals remain
available and no missing response cost is invented.

Without effective daemon feature state, relevant local configuration is checked
read-only. Enabled flags, including flags in potentially selected profiles, are
conservative coverage warnings rather than proof of the current runtime mode.
Missing optional configs, including paths underneath a regular `.codex` file
instead of a directory, are treated as absent rather than unreadable. Scanning
continues to higher ancestors, and a real config added later is checked again.
Permission/I/O errors, symlink loops and malformed existing configuration still
produce a coverage warning; Codexometer does not delete or rewrite `.codex` entries.
This fallback cannot establish hidden CLI overrides, remote configuration or
unobserved usage from another machine. Those existing observation limits remain;
Codexometer does not change Codex's compaction configuration.

Model, speed and permission changes are confirmed against the running thread
rather than treating a queued settings acknowledgement as success. Verification
uses resume without overrides, stays bound to the original connection, and does
not retry mutations or block approval/event processing. Account changes refresh
the model/options catalogue while retaining the observed conversation.

The requested model remains the fallback when actual per-response model evidence
is unavailable; durable usage records do not supply model or billed-tier fields.
Diagnostics explicitly distinguish requested-model attribution from a matching
live reroute. Current Codex rollout files do not persist transient model-reroute events, so a reroute cannot be
reconstructed from that source alone. When Codexometer and the CLI share the
managed daemon described above, Codexometer keeps a live subscription and
matches reroute and token-usage events to rollout calls by thread ID, turn ID,
cumulative token checkpoint, and the complete response token breakdown. For a
subscribed thread, costing waits for one refresh when that exact match is not
yet available; a matching notification uses the resolved model, otherwise the
call safely returns to requested-model pricing. A call awaiting that decision
is kept in a separate pending count and does not enter the cumulative priced or
unpriced totals. This makes finalized accounting monotonic; a quota observation
that overlaps pending or newly finalized accounting is deferred instead of
silently moving its learning baseline. Late attachment, disconnects,
ordinary non-daemon clients, and already historical reroutes also retain
requested-model pricing rather than being guessed; these remaining coverage
limits are one reason confidence never rises above Medium. Ordinary input, cached input,
cache-write input, and output are priced separately; requests above the
published 272,000-input-token threshold use the corresponding long-context
rates where OpenAI publishes them. Unknown models or missing price classes fail
closed as `UNPRICED USAGE` rather than being guessed or treated as free.

**Why can Sessions show Auto-review tokens without a Quota cost?** OpenAI says
[ChatGPT Auto-review safety checks do not use the plan allowance](https://help.openai.com/en/articles/11369540-using-codex-with-your-chatgpt-plan).
Codexometer keeps their token counts and activity, but excludes confirmed plan
reviews from quota learning. It looks for a native Guardian thread on the OpenAI
provider, the `codex-auto-review` model, and a matching Codex plan usage event.
For exact responses that event must be the next rollout record by ordinal in the
same turn, with the same token breakdown. Without that evidence, a review can
still show `UNPRICED USAGE`. This is not a $0 API price: benchmark pricing is
unchanged, and a reroute to a different model uses normal pricing.

In the legacy reader, Codex's context-window bookkeeping updates are recognised only when the window
and both complete, explicit zero-token-class breakdowns match its synthetic fill record.
They rebase the local counter without adding response costs, token totals or
model-call graph pulses. Quota learning restarts as `LOCAL ACCOUNTING REBASED`.
Events with a missing or null cumulative total are ignored without replacing
the current baseline, including inherited child history and historical scans.
Missing input/output usage and inconsistent response/cumulative usage instead
restart as `MISSING RESPONSE USAGE` or `INCONSISTENT RESPONSE USAGE`; no costs
are guessed. Unknown model/tier or unavailable pricing remains `UNPRICED USAGE`.
The terminal Quota view retains a bounded issue panel with the reason, originating
session (including a child agent), model and its attribution basis, requested tier,
effort, response/legacy/benchmark source, response ID and timestamp. The panel
fits available terminal space; the browser Quota view shows the latest observed
issue with wrapping. Diagnostics retain accounting metadata, not prompt/reply
content, and are not persisted. A prior issue cannot be assigned to a later
learning restart. Reserve (`gpt-reserve`), custom/preview and provider-specific
model IDs stay unpriced where a price mapping is unverified; display aliases are
not billing evidence.
Core, Extended, and DigBench trials use ephemeral threads that intentionally do
not appear in normal persisted session telemetry. While a subscription-funded
benchmark suite is active, Quota views replace the numeric API-equivalent
estimate with `SUBSCRIPTION BENCHMARK ACTIVE` instead of presenting partial
accounting. When each trial finishes, its authoritative benchmark usage is
folded into the same process-local accounting used for quota learning; missing,
inconsistent or unpriceable benchmark usage fails closed with separate reasons
and restarts the learning anchor. Complete raw response usage takes precedence
over cumulative/context snapshots, each response retains its observed/requested
model, and identical notification replays do not duplicate costs.
Benchmarks funded by `CODEXOMETER_BENCHMARK_API_KEY` are excluded because they
do not consume the displayed subscription quota. Benchmark threads remain
hidden from Sessions; hiding presentation does not exclude their aggregate
subscription impact from Quota views.
The embedded rates come from the
[official OpenAI API pricing page](https://developers.openai.com/api/docs/pricing)
and were last reviewed on **2026-12-12**.
Every Quota presentation repeats that retrieval date and a terminal hyperlink
to the source in its footer when the terminal is wide enough, matching the
Benchmark view and making stale compiled pricing conspicuous wherever a priced
figure appears.

Each refresh brackets the account quota request with local accounting reads.
If their cost, finalized-call, or pending-call counters differ—or a call is
still pending—`OBSERVATION DEFERRED` is shown and no sample is taken, preventing
a response completed during the request from being paired with the wrong quota
snapshot. Learning starts with a stable quota percentage and cumulative local
API-equivalent cost anchor. A pause in activity does not expire or reduce clean
movement. The backend may revise an upcoming rolling-window reset timestamp;
Codexometer retains the earliest observed boundary and does not restart merely
because that future timestamp moved. Once the same window advances by at least
five displayed percentage points without a reset or an unpriced call, a sample
is calculated:

```text
central 100% estimate = observed API-equivalent cost × 100 / percentage-point movement
lower bound           = observed API-equivalent cost × 100 / (movement + 1)
upper bound           = observed API-equivalent cost × 100 / (movement - 1)
current spend range   = 100% range × current used percentage
```

The `±1` denominator reflects the integer granularity of the quota percentage.
For multiple samples the UI reports the median lower and upper bounds. One or
two clean samples are `LOW` confidence; at least three samples spanning 15 or
more percentage points can reach `MED` only when both their rounding ranges and
their central capacity estimates agree within conservative spread limits.
Confidence is intentionally capped at Medium because local telemetry cannot
prove that no other machine, cloud task, unobserved client, or server-side model
reroute outside the shared-daemon subscription also affected the account quota.

An interval is discarded and re-anchored if its earliest reset boundary passes,
used quota falls, the account or window definition changes, finalized counters
regress, the quota moves five points without any matching priced local call, or
an unknown/unpriced model occurs. The learning readout retains the reason, for
example `RESTARTED: WINDOW RESET`, `WINDOW DEFINITION CHANGED`, `LOCAL
ACCOUNTING REBASED`, `UNPRICED USAGE`, or `LOCAL COVERAGE GAP`, while new
clean movement accumulates. It never silently returns to `0/5PP`. Even a valid
estimate can still vary with reasoning effort, model mix, caching, prompt
shape, and backend quota weighting, so compare ranges and sample counts rather
than treating the midpoint as a fixed entitlement.

Estimator samples remain process-local and are never written to disk. Codexometer
requests the current account email from the same local app-server and immediately
reduces it to a one-way fingerprint. Neither is persisted.
If an older app-server cannot provide an account identity, the estimate fails
closed as `ACCOUNT ATTRIBUTION UNKNOWN` rather than mixing indistinguishable
accounts.

The estimator trade-off is that quitting Codexometer discards every learned
sample and its in-memory learning anchor. On restart it can reconstruct cumulative priced usage
from local rollout telemetry, but the current quota percentage and cost become
a new baseline: the display returns to `LEARNING` and needs another five clean
percentage points of movement before producing an estimate. Medium confidence
must also be earned again from three qualifying samples spanning at least 15
percentage points. Frequent restarts can therefore delay an estimate
substantially, especially for a slowly moving weekly window.

At most 12 samples per account/window are retained in memory and samples older
than 45 days are ignored. No token event, model-call record, prompt, response,
session ID, email, or account ID is stored. Run `codexometer --demo`, then
refresh once with `r`, to preview a learned estimate without consuming quota.

## Themes

Press `t` to cycle:

1. **Hacker** — the default green CRT telemetry console.
2. **Rust** — a warm amber monitor with weathered brown shadows.
3. **Blue Steel** — cool blue instruments on a dark slate background.
4. **Ultraviolet** — purple phosphor with magenta highlights and plum shadows.
5. **Nightshade** — vivid royal-purple instruments on a deep plum screen.

The default remains the original green hacker-terminal presentation.

## Views and quota presentations

![Quota Bars in Hacker, showing short-term and weekly quota beside aligned reset-cycle gauges](assets/screenshots/quota.png)

_Synthetic quota data; the gauges and controls are rendered by the real TUI._

The top-level tabs are **Quota**, **Sessions**, **Usage**, and **Benchmark**. Within Quota,
choose one of these five views with its sub-tab or `v`:

1. **Bars** — chunky quota bars, with one full-width rate-limit window per row.
2. **Pace** — elapsed-window time on X and 0–100% consumption on Y, with a
   diagonal steady-consumption line and a red/amber/green background. Above
   the diagonal means over pace; below it means headroom.
3. **Pie** — clockwise-filled circles rendered on a 2×4 sub-cell Braille canvas
   with a two-tone reset-cycle ring around each pie. Both start at 12 o'clock
   and fill clockwise. Look for **PIE // … USED** and **RING // … ELAPSED**,
   or a compact **RING … ELAPSED** label beside the countdown on narrow cards.
4. **Fuel Tank** — a reverse gauge whose bright segment shows remaining range
   and whose dark segment shows consumed capacity, labelled from Empty to Full;
   one full-width tank appears per row. Its reset-cycle comparison also drains
   backward and aligns exactly with the tank's first and last inner cells.
5. **Resets** — available reset credits, grant dates, expiry dates and backend
   descriptions. Expiring credits appear first, non-expiring credits last.
   Scroll with Up/Down or Page Up/Page Down when necessary.

With Codex 0.175.0 or newer, a default gateway configured with `usage_url` may
return its monthly USD spend instead of ChatGPT quota. The terminal and browser
show the reported amount and, when configured, a cap and rounded usage gauge.
An uncapped account has no percentage gauge. Codex's cap status, not a rounded
`100%`, determines whether the cap was reached. Gateway spend is neither
ChatGPT credits nor an API-equivalent estimate, and doesn't enable resets,
quota-driven model changes or scheduled work that needs confirmed ChatGPT quota.

<details>
<summary>See Pace in Nightshade</summary>

![Quota Pace in Nightshade, with current consumption, safety reference and projected trends for two windows](assets/screenshots/pace.png)

_Synthetic quota data: the short-term window is above steady pace; the weekly window is just below it._

</details>

Pace uses terminal-cell backgrounds and densely plotted, continuous
Braille strokes for traces, trends and the safety reference. The
current dot is bright; the observed trace is pale for contrast against the dark
background. Click **Trend** (`g`) to cycle **Window Start**, **Last 30 Minutes**,
**Last Hour**, **Last 24 Hours**, or **Off**; recent intervals are skipped until
at least one quota window has enough uninterrupted observations. A window
without that coverage reports `TREND UNAVAILABLE` rather than using another
interval. **Window Start** is the default and uses the current dot and origin,
so it needs no earlier observations. Click **Trace** (`h`) to hide/show the
path; it is on by default. The continuous trend starts at the selected interval's
beginning, passes through the dot and continues to the plot boundary. It is
green if projected consumption at reset is at most 100%, dark red otherwise.
These are coarse linear estimates, not OpenAI forecasts. History is bounded,
in memory only, collected at each quota refresh even on other tabs, and cleared
when the account or quota cycle changes. Failed refreshes leave gaps rather
than connecting an invented path. Graphs share rows when width permits, add
rows for extra windows, and fall back to compact readouts when too small to plot.
Unknown window timing cannot be graphed. The browser offers the same graph
and trend choices with smoother SVG lines, directional arrows and backgrounds.

The reset shortcut opens Resets and asks for confirmation before redeeming.
When individual credit details are supplied, Codexometer sends the ID of the
soonest-expiring available quota-reset credit it can identify. That ID remains
fixed through confirmation and any retry of an uncertain request; it never
silently switches credits. A credit that expires or disappears before a new
request is submitted requires a fresh confirmation.

An amber warning such as `⚠  RESET EXPIRES IN 2D 4H` appears immediately before
the normal `[ RESET // N ]` button when a known available reset has less than
72 hours left by default, even below `--reset-threshold`. Clicking the warning opens
**Quota → Resets** without arming confirmation or submitting a reset. It
underlines on hover, shortens on narrower terminals and moves onto an extra
row when necessary. This is an expiry
warning, not a recommendation to reset unused quota. Redemption still requires
fresh account data and explicit confirmation. The Resets view always permits
review regardless of usage percentage.

The Resets page repeats the actual countdown, for example
`FIRST EXPIRATION IN 2D 4H // within 72 hours`: the first value is the remaining time
until the earliest known expiry; the second is your configured warning lead time.

The confirmation explicitly warns that unused allowance does not carry over or
stack and that the weekly reset schedule changes. Treat an expiry warning as a
prompt to **review**, not a recommendation to redeem immediately. When expiry
information is missing or incomplete, both the inventory and confirmation say
so: no warning does not prove there is no upcoming expiry, and undisclosed
credits may expire sooner than the selected known credit.

Set the lead time with `--reset-warning-hours HOURS`: for example,
`./codexometer --reset-warning-hours 24` warns one day ahead, while
`./codexometer --reset-warning-hours 168` warns a week ahead (useful for testing
with a known later expiry). `--reset-warning-hours 0` disables expiry warnings
and their threshold bypass, without disabling the consumption-based reset
button or the Resets view. Use whole, non-negative hours. This setting does not
invent credit details or change expiry dates; it applies to the current launch.
Keep the option in your usual shell alias or launch command to retain it.

Credit details are optional and may be capped by the backend. The view shows
how many of the available credits have usable details; earliest expiry means
**earliest known**, not a guarantee about undisclosed credits. If only a count
is available, expiry is unknown and the backend chooses the credit; its default
selection order is not guaranteed by the public protocol. A supplied null expiry
means “does not expire”; an omitted expiry field means “unknown”. Credits with
unknown expiry remain visible with a disclosure, but are not selected as the
earliest known expiry. With no comparable expiries, the backend selects the credit.
Reset-credit expiry is separate from the
automatic quota-window reset date.

### Usage: account history and breakdowns

![Usage Daily in Hacker, with account summary metrics and a year of activity shown as a heatmap](assets/screenshots/usage.png)

_Synthetic account history; brighter cells indicate more token activity._

**Usage** is a read-only companion to Codex CLI's `/usage` command. It fetches
`account/usage/read` through a short-lived local Codex app-server using your
prevailing ChatGPT login. No model turn is started and no reset credit is used.
It does not require the shared-daemon configuration used for live Sessions events.

Usage views appear as clickable subtabs, like the views within Quota. Press `v`
or click **View** in the terminal footer to cycle through them; `Tab` still
switches primary tabs. Range, grouping and date navigation sit on a separate
contextual control row. Breakdown/Windows have a single **Group** control showing
the selected dimension. The browser uses matching view subtabs (retaining its
Monthly rather than Weekly token chart).

Breakdown and Windows use theme-coloured bars with alternating solid/shaded fills,
prominent dates/totals and dimmed supporting metadata. Unknown attribution is
neutral, not an error. Partial/approximate accounting and stale data have warning
labels. Historical window totals use amber from 80% and red from 100%; category
bars do not inherit these warnings, and historical totals are not live quota alerts.
The numeric column identifies relative usage or credits in Breakdown, and
**QUOTA USED** in Windows, where each value includes a `%` suffix and represents
percentage points of the whole historical allowance—not a share of usage so far.

- **Daily**: a GitHub-style activity grid, with seven weekday rows and
  one column per week. More tokens mean brighter theme-coloured blocks.
- **Weekly**: tokens summed into Sunday–Saturday weeks; the current week is partial.
- **Cumulative**: a running total of those weeks within the selected window,
  not the account's lifetime total.
- **Breakdown**: daily account usage split by surface, model, feature
  (thread source), or task-start trigger when OpenAI supplies that attribution.
- **Windows**: historical allowance windows with consumed percentage,
  coverage, approximation and accounting-completeness indicators, plus the
  available breakdowns for each window.

The new Breakdown and Windows views are available in **both terminal and web
mode**, including read-only web mode. In the terminal, `g` cycles the grouping,
`←`/`→` (or Page Up/Down) select an older/newer reported day or period, and
`↑`/`↓` scroll a long category list. The controls are also clickable. In the
browser choose the view/grouping and use the Older/Newer buttons. No model turn,
approval, reset, or write-mode opt-in is needed.

The additional reports follow the backend contracts used by Codex CLI analytics:

| Read-only endpoint (under `/backend-api/wham`) | Requested range | Meaning |
| --- | --- | --- |
| `/usage/daily-token-usage-breakdown` | Latest 30 UTC days, `group_by=day` | Despite its name, the consumer report is **relative usage**, or explicitly reported **credits**, not a token count or quota percentage. |
| `/usage/plan_limit_history?days=7` | Latest seven days | Historical allowance periods; basis points are divided by 100 to obtain percent of **that period's** limit, not today's limit. |

These are optional internal backend routes, not guaranteed public app-server
methods. Availability depends on account/server rollout. A 404, auth failure,
timeout or malformed report leaves the other report and token views usable.
Each refresh replaces the reports with the latest official responses. An
unavailable individual report is labelled unavailable, not recovered from disk.
If the whole refresh fails, the current run can retain its last successful
snapshot with a visible stale/error warning. Account/workspace identity is
checked before and after fetching; no cross-run cache is consulted.

Only dimensions supported across a refreshed daily range are displayed: if
attribution is missing, surface totals remain available and unsupported groups
say so. Alternate groupings describe the **same** usage and are never added
together or combined with local tokens. Empty or unknown accounting does not
become an invented zero; period percentages may exceed 100% and incomplete
periods can change later. Signed corrections are retained numerically (negative
values do not draw positive bars). Approximation, coverage and boundary tolerance are
preserved. The period endpoint is **not a reset-event audit**: it cannot reliably
distinguish a manually redeemed reset from a centrally scheduled reset.

Usage data is **not persisted locally**. Every run fetches history from OpenAI;
there is no local ledger, retention policy or historical rollout reconstruction.
The requested 30-day/seven-day ranges above are not claims about the backend's
maximum supported lookback. These views navigate actual reported buckets;
the 6/12-month switches below apply only to the three token charts.

Choose **6 months** (`6`) or **12 months** (`1`) with the range buttons. These
represent 26 or 52 Sunday-based weeks including the current partial week,
not exact calendar-month boundaries. The default is 12 months. Selection applies
instantly to all three views without refetching, resets paging, and is remembered
while switching tabs for the current run. Cumulative restarts from the beginning
of the selected range; the separately labelled lifetime summary does not change.

Daily uses five intensity levels (zero and four positive levels), scaled to
the highest daily token count across the selected range, so colours remain
comparable when paging. Future days stay blank. A Less/More legend and the peak
daily count explain the scale. All Usage views prioritise showing the full
26 or 52 weeks: compact cells/bars and reduced gaps on narrower terminals, expanding
when space allows. Daily fits a year at 60 terminal columns; Weekly/Cumulative
need 64 columns, including their vertical axis. Daily cells grow to approximately
square blocks when both width and height allow; very short terminals request
more height rather than dropping weekday rows.

Weekly and Cumulative use theme-coloured fractional block bars, automatically
scale their vertical axes to the visible values, and fit as many periods as the
terminal allows. Only terminals too narrow for the selected number of weeks need paging; these
open on the newest periods. Click **Older/Newer** or use
`←`/`→` or `Page Up`/`Page Down` to browse the rest. Daily pages by whole weeks.
Dates beneath the graph
identify daily dates or weekly start dates. Widening the terminal reveals more
periods; resizing does not change the underlying data. Period buttons support
mouse clicks and hover highlighting, and the period remains selected when
switching tabs. `Tab` and `Shift+Tab` still navigate the main tabs.

As in Codex's chart, the available display range is 52 Sunday-based weeks ending
in the current UTC week. Missing dates in a supplied history count as zero;
invalid dates, negative values, future dates, and dates outside that range are
ignored. Duplicate dates are summed. The compact summary shows the server's
separately reported lifetime tokens, peak daily tokens, current and longest
streaks, and longest running turn when available (`—` otherwise).

History refreshes when you enter Usage, on the normal refresh interval while
Usage is selected, or with `r` / the Refresh button. OpenAI's account-wide daily
totals are authoritative and can fill days when Codexometer was not running.
Usage does not scan local rollouts or merge machine-local counts into the
account's history. Sessions telemetry and API-EQ observation are unchanged.

Older CLI versions or unsupported accounts can return an unavailable/error
state; unavailable history is never silently presented as an empty account.
A failed refresh may leave the last successful **in-memory** snapshot visible
with a stale/error warning; quitting discards it. On reopening, history must be
fetched from OpenAI again.

The original `account/usage/read` endpoint supplies daily **total tokens**. The
new relative-usage and allowance reports remain separate; the Usage tab does
not infer historical token-type splits or API-equivalent cost. `--demo` includes
sample history for previewing the charts.

### Other top-level views

The other top-level views are:

- **Sessions** — the session command centre: inspect context, track activity,
  and respond through eligible live approval and reply controls for the selected
  session. It automatically establishes a zero baseline across locally active
  Codex sessions when Codexometer starts. The **SESSION TOTALS** readout follows newly appended
  token telemetry in a compact summary strip: **TOKENS**, visible **SESSIONS**,
  **ACTIVE**, **WORKING**, **APPROVAL**, **INPUT**, **ERRORS**, and **CHECK*** counts. CHECK* means inferred
  inactivity, not a confirmed request. Linked agents are already included in
  parent sessions and are not counted again. Tokens retain the existing measurement
  baseline (including previously dismissed sessions); the session/state counts
  describe currently visible rows. Elapsed time and average rate
  remain underneath when space permits. Beside the summary, `(Z)ERO` resets the
  measurement baseline, the two-line `CL(O)SE ALL` dismisses all matching rows, and
  `CLEAR CHEC(K)` dismisses only matching rows flagged for inferred inactivity.
  Both dismissal actions include off-page matches, leave Codex sessions running,
  and keep measurement history. On very narrow terminals, use `k` when the
  Clear Check button does not fit.
  Account-wide quota details live in Quota, not Sessions.
  During unavailable observation, live state counts show **—**, not zero.
  Active sessions are checked once per second and the idle cadence relaxes to five seconds.
  The Sessions tab light and status label pulse between bright and dim amber
  whenever any session needs input, approval, or a check. With nothing waiting,
  they pulse green while at least one session is working and remain steady green
  while the Codex runtime is healthy but idle. They turn red only when local
  runtime health is observable and Codex is down, and remain dim when runtime
  health cannot be established. Below,
  every independent root session has a metrics box and its own graph.
  Spawned-agent descendants with an explicit Codex parent link are recursively
  aggregated into the root row, with a linked-agent count when nonzero and space permits.
  Below tokens, each row prioritises the latest observed model, reasoning effort and Fast setting.
  Lower-priority metrics include model calls and latest activity, latest/peak time to first token, and
  latest/peak output size. All graphs add one thin vertical block bar on the
  same 30-second tick, after a fresh boundary read. Account quota observations
  are retained internally to estimate each session's share of quota movement;
  the summary strip does not repeat the Quota tab's account readout.
  Every session row shows its share of
  locally observed tokens and an explicitly labelled, local-only estimate of the first quota
  window's movement, apportioned by that share. A root discovered part-way
  through an interval gets an honestly labelled partial first bar and its rate
  uses that root's own observed lifetime. New bars enter on the right, older
  bars move left, and each Y axis automatically rescales to its visible samples.
  An open root with an observed completed turn and saved reply can receive a
  theme-primary `TURN COMPLETE` badge: a result is ready, not necessarily a request
  for input. A linked child completing does not imply that its root turn is complete,
  and ongoing work in the group suppresses the completion badge.
  Confirmed input and approval requests retain warning colours. When Codexometer finds the default shared
  Codex app-server socket, it reads the server's per-thread runtime status and
  uses the exact `waitingOnApproval` and `waitingOnUserInput` flags for
  `APPROVAL NEEDED` and `INPUT NEEDED`. If no shared server is available, an
  otherwise active open session with no new token or rollout activity for three
  minutes receives `CHECK SESSION`: a deliberately uncertain prompt that can
  also mean a long-running local tool. Subsequent activity from the root or any
  linked agent clears the uncertain group-level warning.
  Fallback activity detection uses owned event timestamps and observed file-size
  changes as well as modification times, since Windows can retain an old
  modification time while a rollout writer remains open. Plain and compressed
  histories share these signals; identical restoration, unchanged polls and
  repeated reads of an incomplete record do not invent new activity.
  Startup examines the last 256 KiB, extending backward by at most 4 MiB to
  include an overlapping record. Records larger than the existing 4 MiB baseline
  limit, incomplete records, future timestamps and inherited parent events are
  conservatively excluded from timestamp-based freshness; later complete records
  are still checked. These cancellable, bounded activity scans do not recount tokens.
  Confirmed failed turns instead enter **ERRORS**, with an amber **MODEL BUSY**
  badge for server-reported model capacity, **MODEL UNAVAILABLE** when the provider
  cannot find the selected model, **CAPACITY RESTRICTED** for policy-restricted
  capacity, **HOOK DENIED** when a workspace inference hook blocks a request,
  and **TURN FAILED** for other failures. Codex 0.172+ also distinguishes
  **API KEY SPEND CAP**, **PROJECT SPEND CAP**, and **ORG SPEND CAP**. Codex
  0.178+ also reports **GATEWAY SPEND CAP**. These are billing limits, not
  ChatGPT quota-reset signals. A goal stopped by a spend cap does not resume
  automatically when subscription quota recovers. A hook
  denial is not a quota or capacity signal; inspect the supplied explanation and
  workspace policy before retrying. Codexometer never bypasses the hook.
  The row, full detail and attention pill retain the observed error message;
  capacity is not interpreted as quota exhaustion. Both the shared app-server's
  failed-turn/error events and local rollout error records are supported. Errors
  that Codex is still automatically retrying remain **WORKING**, as do non-turn
  failures such as a rejected steering attempt. A new turn on the affected
  thread clears its prior failure;
  stale events from older identified turns cannot fail the new one. Errors from
  linked agents propagate to the parent row, below pending approvals and questions.
  No prompt is automatically retried and no model is automatically switched.
  With a connected shared app-server, a stopped error state retains the follow-up
  composer: type `continue` to try another turn, or use `/model` (and other
  supported settings commands) to recover. This includes Codex's
  [`systemError` runtime state](https://learn.chatgpt.com/docs/app-server#read-a-stored-thread-without-resuming);
  it is not treated as a running turn. Recovery always checks the
  live state before sending. Retrying turns, pending approvals/questions, unknown
  or unloaded sessions, and uncertain writes keep their existing capability
  guards. Local-only observations cannot grant control, and authentication,
  network or quota problems may still require action in Codex or your account.
  With a shared app-server, working-command headings also show elapsed time or
  completed duration when Codex supplies valid item lifecycle timestamps.
  Codex 0.166.0's item fields and older notification-envelope fields are supported;
  missing, future or inconsistent times do not produce a guessed duration.
  Browser timers describe the last successful observation and freeze if the feed
  becomes stale. These display-only times do not change freshness or API-EQ totals.
  Experimental attached forks remain independent session rows rather than spawned
  sub-agents; their inherited parent response records are not billed again.
  **INPUT** is reserved for observed blocking questions/requests, not a completed
  turn without a final reply. Normal completion remains **TURN COMPLETE**.
  Codexometer never guesses `APPROVAL NEEDED` from inactivity. Closing the CLI
  releases its per-thread writer lock and clears every attention badge.
  A session already included in the current Sessions recording can remain as an
  `IDLE` historical row so its completed metrics and graph are not discarded.
  Click the themed `[×]` in a session metrics box to hide that row for the
  current run without closing or altering the Codex session. Codexometer keeps
  collecting its telemetry while hidden and restores the row automatically
  when tokens, model calls, turn timing, durable activity, or attention moves
  forward, or when an inactive session becomes active again. An alert already
  visible when `[×]` is clicked is dismissed with its row; a later new or
  changed alert restores it. Zeroing session monitoring also restores every dismissed
  row. With the keyboard, `Down` initially selects the top row, `Up` initially
  selects the bottom row, subsequent arrow presses move the highlight, and `x`
  closes the selected row. Close All applies the same dismissal and automatic
  return behavior to all rows. On narrow terminals its label becomes `[××]`
  with `(O)` below it; Zero shows `0` with `(Z)`.
  Close All is immediate by default. With `--confirmation require`, click or
  press `o` once to arm it, then again within five seconds to confirm. `Esc`
  cancels. Changed visible rows require fresh confirmation; switching views
  or Zero cancels an armed action.
  Close All is disabled when no rows are visible.
  Clear Check uses the same confirmation setting and leaves working, approval,
  input, error and completed rows alone, including pending quota-profile reviews.
  A dismissed Check* row comes back when new activity or a new alert is observed.
  When the terminal cannot fit every root, use Page Up, Page Down, or the mouse
  wheel over the session list to page through the rows. Wheel over a detail pane
  to scroll only that session's text instead.
- **Benchmark** — runs the selected scope from the active Core, Extended, or
  conditional DigBench suite, or the active suite's complete catalog, against
  the selected or complete set of compatible model/reasoning-effort pairs.
  Results arrive sequentially in a ranked table with task, outcome, wall time,
  tokens, and estimated standard API-equivalent cost.
  Filter the table to all, passed, or failed trials. Scroll a long result matrix
  with Page Up, Page Down, or the mouse wheel. Click any column-heading button
  to sort by that field; click it again to reverse the order.

The layout responds to both terminal dimensions and the number of rate limits
returned by Codex. Header, status, errors, footer, and meter grid divide the
available rectangle proportionally. Bars and Fuel Tank flow
one meter per row. Codexometer does not hardcode the currently returned window
set: it renders every primary and secondary window from every limit bucket,
including a 300-minute window as `5 HOURS`, plus an effective monthly credit
limit when present. When more limits arrive,
horizontal views remove decorative row gaps before compressing the cards, while
Pie adds rows or columns only when each radial card retains a useful width.
Meter rows always use identical heights; indivisible spare rows become quiet
space above the footer instead of stretching one quota block more than another.
Pie uses at least two columns when multiple limits exist, adding rows when that
preserves more radial detail and adding columns when the terminal is wide
enough. Pace uses as many graph columns as remain readable and scales
both axes to each card's remaining space. Bars and Fuel Tank show a
`RESET CYCLE` bar with the same width and active colour as the main display.
Pie uses the same colours in its outer ring instead. The label and countdown
stay separate; very short pie cards keep the text when the ring will not fit.
Its percentage is elapsed time from the calculated window start
(`reset - duration`) to the next reset. When Codex supplies a monthly reset but
not a cycle start, the card says `CYCLE START UNAVAILABLE`, shows the known
countdown, and leaves the comparison bar unfilled or omits the pie ring.
Pace instead shows elapsed time on its X axis and retains a separate reset
countdown. Every visualization receives its card's remaining width and height,
and resizing the terminal
immediately reflows and rescales it. The underlying values and reset information
never change with presentation.

Session monitoring is deliberately separate from the percentage gauges: no token
ceiling is exposed for those quota windows, so a percentage-based bar would be
misleading. It follows the local token telemetry underlying Codex's live
[`thread/tokenUsage/updated`](https://developers.openai.com/codex/app-server)
data, rather than the delayed account activity
summary. A separate process cannot subscribe to another Codex process's
app-server connection, so Codexometer incrementally observes the equivalent
`token_count` records written to local rollout files.

This is local activity telemetry, not account-wide billing data. It can combine
multiple sessions using the same local `CODEX_HOME`, but it cannot see Codex
activity on another computer, in a different Codex home, or in a cloud session
that is not writing locally. Token totals normally appear when Codex emits usage
for a model response, not token-by-token while a response is streaming. Raw token
counts also do not reveal or reproduce the backend's quota-weighting rules, so
they should not be converted directly into the percentage gauges.

Session rows represent recently active rollout roots plus open CLI sessions
waiting for input, not a guaranteed list of every terminal process. Two
independent CLI tabs have different root thread IDs and therefore remain
separate rows.
`thread_spawn` descendants,
including nested descendants, are folded into their root by following persisted
parent IDs. Review, compact, or other internal work that lacks an explicit
parent is never guessed onto a root; if observed, it appears in an
`UNATTRIBUTED // INTERNAL` row. When Codex records inherited child history, the
Sessions honors its ownership boundary so copied parent telemetry is not counted
twice. Legacy spawned-agent rollouts without an ordinal boundary are separated
at the child session timestamp: inherited cumulative totals establish the child
counter baseline but are not reported as new usage.

Select the **AGENTS** count or use **`/subagents`** to inspect the selected
session's linked workers. The picker shows each known agent's status; open
one to read its completed transcript without switching the parent composer,
moving approvals, or changing token totals. Transcript reads require a
connected shared app-server and omit turns that cannot be attributed to the
child (including inherited parent history).

Codex thread links in replies and transcript previews open **read-only session
previews** without switching the current session. In the terminal, click an
underlined link or press **L** to pick from the links on screen; press **Esc** to
go back. In the browser, activate the link with a click or **Enter**. **Back**
returns to the original reply without discarding a draft. Linked agents use
the same attributable-history rules as `/subagents`. Use **Open session** or
the separate **Resume** action to switch; previewing alone does not mark a
turn read or start work. Resume is unavailable in read-only web mode.

Previews require a connected shared app-server (Codex 0.170.0 or newer), a
ChatGPT account scope, and a target that the current account can verify.
Unverified targets, archived sessions and agents with unknown ownership are
not opened.

Use **`/ps`** from a live session's command browser to list the background
terminals reported by its shared app-server. The read-only panel shows the
command and directory, plus a PID only when Codex provides one. Refresh with
**R** in the terminal or **Refresh** in the browser. It never stops a process.

Attention detection reads only content-free lifecycle metadata, per-thread
writer-lock state, and—when available—the shared app-server's runtime thread
status. A held writer lock plus a completed turn reliably identifies an open
CLI waiting at its prompt. Without a shared server, three minutes without any
new rollout-file activity produces only `CHECK SESSION`, because persisted data
cannot distinguish an approval wait from every long-running local tool. The
context preview does not infer attention from prose. A linked child's attention
state is folded into its root
so one remote Sessions row identifies the CLI session that needs intervention.
A definite approval signal takes precedence, then definite input, then the
inferred check state when linked members have mixed states. Because `CHECK
SESSION` is only an inactivity inference, fresh activity anywhere in the group
suppresses a stale sibling's check; definite input and approval are never
suppressed this way.

**Finding a session:** press **F** (or click **FILTER** in Session Totals) and
type part of its name, directory or session ID. Matching is immediate and
case-insensitive, and combines with the selected status category. **Enter/↓**
returns to the matching live rows; **Esc** in the field clears the filter.
Totals and attention pills still cover all live sessions. Selecting a pill
reveals its session even if it was filtered out. On a shared app-server, names
follow Codex rename events and are refreshed on reconnection; ordinary CLI
sessions still use Codex’s local name index.

<a id="finding-an-older-conversation"></a>

**Finding an older conversation:** choose **`/resume`** in the slash-command
browser. In the terminal Sessions list, press **R** or **/** or click **Resume**,
even with no live session to select. The web Sessions page also has a
**Saved sessions** button.
With a shared Codex **0.170.0+** app-server signed in to ChatGPT, the picker
starts with recent non-archived saved sessions. Type part of a session name to
filter, regardless of case; Resume does not search paths, IDs or conversation
text. Codexometer loads saved-session metadata in the background and filters
it in memory. Verified matches appear without waiting for older pages. The
index is cleared when the shared connection or account changes. Transcripts
load only when you open a preview, and preview and resume still verify the
target with Codex.
Leave the field empty to browse unnamed sessions too. If the search has
not reached the end of the saved list, choose **Search older sessions** to
continue. **Time ago** shows when Codex last updated each session; a dash means
Codex did not report a timestamp. In the **SAVED // SESSIONS** box, use **↑/↓** to move the cursor
through the results and **Enter** or **R** to resume the highlighted session.
While the search field is focused, **R** types normally. Use **→** or click a
match to preview up to ten completed turns without resuming. Saved replies
and linked-agent transcripts use the same Markdown formatting as live replies.
**Resume** is available in the writable browser preview. A resumed idle session
has a composer. If the live session takes longer to appear, the picker keeps waiting.
If the outcome is unknown, check Codex before trying again; Codexometer does
not automatically resend the request. Resume does not send a prompt; existing
automation, such as an active goal, still follows Codex's rules. The read-only web
app offers the same search under **Saved sessions** without the Resume action.
This does not build a separate on-disk index or change the live Filter box.

**Starting a conversation:** in the terminal Sessions list, choose
**New session** next to **Zero** and **Close all** (or press **N**).
In write-enabled web mode, choose **New session** beside **Saved sessions**.
With the same shared server, this opens a blank composer without creating a
Codex thread. Check the working directory, then send the first message to
start it using Codex's normal defaults. In the terminal, if Codex has no trust
decision for the directory, **Trust & send** shows the exact path and asks
you to save trust before starting. **Esc** goes back without losing the draft.
Trusted folder settings and hooks can run before the first message; this
confirmation is required even with `--confirmation none`. Codexometer never overrides
an untrusted decision or grants trust to a broader path. If Codex expects a
Git repository root, select that root. The browser still requires a directory
already explicitly trusted in Codex. Type **`/resume`** or choose **Resume**
(**Saved sessions** in web mode) in the draft to open an existing conversation instead.
Closing the picker returns to your draft. Closing the draft before sending
creates nothing. Strict confirmation mode reviews the exact folder and first
message before sending. If Codexometer cannot verify a send, it will not retry it.
This is a Sessions control; there is no `/new` slash command in Codexometer yet.

With Codex 0.176.0 or newer, a workspace can disallow local sessions on this
device. Codexometer reports that policy before creating a thread, loading a
saved thread or asking to grant folder trust. Saved previews are still
readable, and sessions already loaded by Codex can still be opened.

Named sessions show `<short session ID> // <name>` in the left telemetry panel's border
title, with the directory path inside the box beneath model information when
space permits. Names come from the local
Codex session index and refresh after
renames; unnamed sessions retain their ID/directory presentation. The web Sessions
view uses the same names in selectable headings, with the directory inside the
panel; full detail also identifies the named session. Attention pills use the
same short ID and session name (directory fallback when unnamed), shortening
their labels as space tightens. Click a highlighted session status to open its
full detail and any native approval/input request; this only navigates.

Terminal session rows keep the state first, then prioritise the fields selected
through `/statusline` in their configured order, in bold. Defaults include the
root session's latest observed model/reasoning, service tier, total tokens and
directory. Model settings are observed selections from persisted turn contexts
and settings events, not proof of the backend-resolved model or delivered speed.
Changes appear once Codex records them; an unrecorded CLI selection cannot be seen.
Child-agent settings never replace the root's selection. Missing fields are omitted;
missing speed information means the tier was not observed, not proof that Fast is off.

The row no longer repeats the directory already shown in its border or the status
already shown in its badge. Generic `ROOT` text and the extra file-activity age line
are removed; linked-agent counts, call activity, available latency/output statistics,
rate and quota-share estimates remain lower priority. Entirely unavailable latency
and output statistics are omitted rather than filling the card with `N/A`.

**AVG TOK/MIN** is average observed tokens per minute since the measurement began
(or the session joined)—not instantaneous generation speed.
The total and all session averages update together every five seconds, unaffected
by mouse movement or keyboard-driven redraws. Start and Zero update them
immediately; token counts and the rest of the interface retain their usual cadence.

`CALLS` counts upstream model-response cycles observed after the current Sessions
baseline, not complete user turns. A single Codex turn can make several calls while using
tools or progressing through an agent loop. `LAST OUT` is the provider-reported
output-token count for the latest such call. `TTFT` comes from the completed
turn's persisted time-to-first-token measurement; older Codex rollouts that do
not contain it omit the statistic (partially available readings still use `N/A`). Spawned descendants contribute these pulses to
the same root row as their token activity.

The per-session quota figure in Sessions is an estimate, not API attribution.
Codex exposes account-level quota percentages and local per-session token
telemetry separately; it does not report which session consumed each percentage
point. Codexometer therefore multiplies the observed account-wide change by a
session's share of locally observed tokens. This assumes that no activity from
another computer, cloud session, different `CODEX_HOME`, or otherwise invisible
client changes the account quota during the recording; if it does, its movement
cannot be separated and will contaminate the estimate. Model choice, reasoning
effort, cache behavior, and private backend weighting can also make equal token
counts affect quota differently.

The UI calls this `EST LOCAL-ONLY`, uses percentage points (`PP`), and never
presents finer precision than the whole-number quota percentage returned by
Codex. `NO INTEGER Δ` means no whole-point movement was observed, not necessarily
zero consumption; a smaller apportioned estimate is shown as `<1PP`. Stale,
missing, late-baseline, and reset-crossing windows do not produce a per-session
number.
Starting or zeroing reads quota before establishing the local token baseline.
These operations are not atomic, so unrelated account activity during the short
boundary read remains another source of uncertainty.

#### Session context previews

![Full session approval detail in Blue Steel, showing preceding commentary, justification, command, working directory and approval choices](assets/screenshots/approval.png)

_Synthetic approval, never executed. Live controls require a connected shared app-server._

Previews are visible by default in the split presentation: the space to the
right of session metrics is shared roughly equally between detail and the token
graph. The preview holds at most two text rows plus the source session and age
when height permits. When that right-hand section is too narrow to split, detail
takes priority over the graph. An empty preview shows `NO CONTEXT`; it does not
automatically change the row's chosen presentation. Each row can independently
switch between graph-only, split, expanded, and full detail as described below.

- **LAST REPLY** is the last completed assistant reply, not a new question. An
  observed local completed-turn prompt is labelled **TURN COMPLETE**.
  For shared-server sessions, **TURN COMPLETE** comes from an observed successful
  `turn/completed` event followed by idle status, independently of whether reply
  text is available or previews are hidden. Failed/interrupted turns and idle
  threads without an observed completion do not receive this label. Starting
  the next turn clears it; a working linked agent suppresses root completion,
  and actual input/approval requests take priority. Attaching after a turn
  finished may miss its live completion event; the next completed turn qualifies.
- **QUESTION** contains an observed blocking input request and any choices.
- **APPROVAL REQUEST** contains an observed approval reason/command when available.
  Full-page terminal and web detail can also show **CONTEXT** above the request:
  the latest observed assistant commentary from that same thread and turn when
  the approval arrived. It remains attached to that request while queued; a
  sub-agent approval never borrows its parent's commentary. Missing context or
  text matching the justification (ignoring case/whitespace) is omitted. This
  requires matching live app-server turn identities; local-only observations
  do not guess the association. Compact/expanded row previews stay unchanged.
  Context is background information, not part of the action being authorised.
- **LAST ACTIVITY** is observed commentary or a command, not proof that input
  is required. Ages describe the last observed event and readings can be stale.
  During a turn, the latest assistant prose and shell command are retained
  separately in both terminal and web session detail: a command does not replace
  the explanation, and new commentary does not hide the command. Commands show
  their last observed running/completed/failed/declined status, or **UNKNOWN**
  when that signal is unavailable. When commands overlap, the latest still-running
  command is shown with a count of additional running commands. Short terminal
  previews prioritise prose; larger views separate the command beneath it.
  Approvals/questions take precedence, the final reply replaces activity, and a
  new turn clears the previous turn's prose and command. This is bounded,
  in-memory, per-thread context—not a full command history or command output.
  Missed events (including before attaching) can leave observations incomplete;
  local-log fallback only reports completion when it was recorded.
- **CURRENT TASK** shows the observed initial prompt while its turn is running;
  **LATEST GUIDANCE** keeps subsequent steering separate. Full detail shows the
  bounded text, and wide terminal rows show short excerpts. Queued prompts stay
  in **FOLLOW-UPS**, not the current task. These fields require live app-server
  events: when attaching mid-turn, Codexometer does not invent a missing initial
  prompt or use an unsent composer draft. After completion, **TASK** and the latest
  guidance remain above the reply until the next turn. Short, wide previews
  drop these excerpts and, if necessary, the session ID and source to keep
  the reply or live activity visible. Full detail retains the context.
- **REPLY // STREAMING** grows from live app-server message deltas; commentary
  remains distinct from final-answer text. Terminal updates are batched through
  the existing active-session refresh (about once a second), not animated typing.
  A completed message replaces the partial text authoritatively. Full terminal
  detail follows a growing reply when already at the bottom, but preserves your
  position after scrolling back. Web detail receives the same bounded live text
  through its normal refresh. Local-only mode retains completed-message fallback;
  missed events are not reconstructed and the existing context length cap applies.

Session replies and assistant commentary support Markdown emphasis: `*italics*`,
`**bold**`, and `inline code` (in backticks). Pipe tables keep their column
alignment with one rule under the headings. If a table is too wide, terminal
detail shows each row as **heading: value** pairs; in the browser the table
scrolls horizontally. Previous replies in terminal history use the same layout.
Commands, approval requests, diffs and fenced code stay literal, and **Copy**
still takes the original Markdown, not the rendered layout.

Terminal session text marks HTTP/HTTPS web links explicitly and underlines both
Markdown labels and visible URLs. Wrapped links and scrolled-in fragments retain
their full destination. In prose, complete inline Markdown links to the HTTPS
domains `github.com`, `openai.com` and `chatgpt.com`, including their subdomains, display
just their underlined label; other domains keep both the label and URL visible.
Custom ports and HTTP destinations keep their URLs visible. Bare URLs, code and
approval requests retain their original visible text. Copy always uses the
original unwrapped source, including Markdown destinations.

When Codexometer runs locally on macOS, left-click a session web link to open it
in your default browser. Codexometer consumes that click before session
navigation or approval handling, and passes the URL directly to macOS without a
shell. Windows and SSH sessions use the terminal's hyperlink gesture (normally
Ctrl-click in Windows Terminal; Cmd+Shift+click bypasses mouse capture in Ghostty).
The macOS fallback is disabled when an SSH environment marker is present. Tiny
text areas under 12 columns and incomplete, oversized or unsupported destinations stay
plain. The version and pricing links continue to use the terminal's native
hyperlink handling.

The selected row receives roughly twice the height of other listed rows when space
permits. Every other row keeps at least three terminal lines, and page size stays
the same; selection changes the allocation, while hover does not.

Select a session with `Up`/`Down`, then use `Left` for less detail or `Right` for
more. Click the left/right half of that row's combined detail/graph area for the
same action on that session. The presentations are:

1. **Graph only:** the token graph fills the row's right-hand section.
2. **Split:** a short detail preview and token graph share that section equally;
   very narrow terminals prioritise readable detail. No approval buttons.
3. **Expanded:** that session's context occupies the full space previously shared
   by its preview and token graph, while telemetry and the other sessions stay
   visible. Its border shows **LAST REPLY**, **LAST ACTIVITY**, **QUESTION**,
   **APPROVAL REQUEST**, or **NO CONTEXT**, just like the compact preview.
   The body retains source/session details and text without repeating that heading.
   Session state belongs in the left telemetry box: its prominent
   **WORKING** badge blinks only its ball, keeping the text and colour steady,
   and uses the same observed-work evidence as the animated dots,
   not merely recent activity. Completion and attention badges take priority;
   starting/zeroing monitoring, observation errors, or inactive sessions
   suppress **WORKING**. Compact previews keep their content-type title.
   Eligible approval buttons sit below the complete command/request
   and source session. If the complete request plus controls cannot fit, a
   highlighted **APPROVAL — OPEN DETAIL →** warning appears beside the navigation
   arrows. Click it, or press `Right`, to review the request in full detail; the
   warning itself never approves anything. Narrow boxes shorten it to
   **APPROVAL →** or **!→**, prioritising the warning if the arrow pair cannot fit.
   Layout is recalculated on every render: dismissing another session or enlarging
   the terminal restores inline approval buttons as soon as the complete request
   fits, and the warning disappears. Shrinking the space hides the buttons and
   restores the warning. A live request that is no longer pending does not
   regain the warning while its old preview awaits a refresh. Unsupported requests
   can still require action in Codex.
   The selected session also offers a follow-up composer here when the shared
   server confirms it is ready for input and the complete context plus composer
   fit. Only one inline composer is available at a time. Click its input, the
   blank row above it, or the hints below it to focus, or press `Enter`.
   Press `Enter` to send; `Esc` leaves the editor without changing the row view.
   Drafts wrap and scroll within spare space, preserving
   the context above. Resizing to hide the composer releases keyboard focus;
   enlarge the window and refocus to continue the draft. Approval requests and
   structured questions do not use this inline composer; use full detail instead.
4. **Full detail:** the existing scrollable Sessions-area view with pinned buttons.
   Its box title mirrors the left telemetry badge (including the blinking
   **WORKING** ball), or falls back to **SESSION CONTEXT** when no badge applies.
   The body keeps content-type headings and source details, but does not repeat
   the session status. The left telemetry box is hidden in this view.
   Use Up/Down, Page Up/Down, or the mouse wheel to read long requests and completed replies.
   `Left` or `Esc` returns to the Sessions overview with the same session showing
   full-width detail. When a reply editor is available,
   `Enter` focuses it instead of changing presentation.

   **Recent turn history:** `Alt+Left` opens the previous completed turn;
   `Alt+Right` moves forwards, eventually returning to live detail. Click
   **Previous**, **Next**, or **Live** for the same navigation. On macOS, the
   labels show `Opt` for the Option key. Use `Option+Left` / `Option+Right`:
   the default Terminal.app and Ghostty word-movement encodings are also
   recognised while the reply editor is unfocused. While typing, those encodings continue to move between words;
   leave the editor before navigating history. These controls
   appear when replies have been retained and space permits; narrow layouts
   shorten the labels, and the hotkeys remain available on short terminals.
   The source, thread ID and observation age sit to the right of the history
   buttons when they fit, or on a left-aligned line below. The age is how long
   ago that context was observed, not how long the turn took.
   Up/Down, Page Up/Down and the wheel still scroll the displayed reply; Copy
   copies that reply. A historical answer stays pinned while queued work runs,
   even if newer completions move it outside the recent-history cache.
   Each session retains up to ten bounded prompt/reply excerpts in memory,
   plus an answer currently being read. Full detail refreshes recent completed
   turns through the shared app-server's read-only `thread/turns/list` endpoint,
   recovering quick answers missed between telemetry updates and allowing
   history to reload after restarting. Older/unavailable servers fall back to
   replies actually observed during this launch; that fallback can miss fast
   turns. Codexometer does not write conversation history to disk.
   Approval controls and the composer always act on the **live session**,
   never a saved turn. Current requests are shown separately under **LIVE
   SESSION** while browsing history; focusing the composer returns to live
   detail and retains your draft.
   History reads request only the server's prompt/final-reply summary items,
   not full command-output logs, and run asynchronously at most every five
   seconds while full detail is visible.

**Unread completed results (shared app-server):** when Codex supplies durable
read state, **TURN COMPLETE** remains highlighted and its completion pill stays
visible until the result is reviewed. In the Sessions list, deliberately select
an unread reply in **wide detail** and keep its result visible for **three seconds**
to mark it read. Selecting another row, leaving wide mode, hiding the reply or
receiving a newer result cancels the timer. Split previews stay unread, even when
scrolled. Opening full-screen Detail explicitly acknowledges the visible latest
completed reply immediately; a result arriving in an already-open Detail page
still needs a fresh review gesture. The completion status remains visible in
subdued styling afterward. Bulk Cycle, restored layouts and hover never start a
reading timer. An older history page cannot acknowledge a newer result.

These receipts are saved by Codex and shared with supported native Codex views,
so reviewed results remain reviewed across restarts. Codexometer does not save a
second read-state database. Read-only web mode displays receipts without changing
them; `--web-control` enables acknowledgement. When durable receipts are unavailable,
existing completion behaviour remains. Linked-agent previews do not acknowledge
the root's result, and approval/question/error controls keep priority.

Whenever visible **LAST REPLY** or **LAST ACTIVITY** text is available, its box offers **[ (C)OPY ]**
in the bottom-right border (split, expanded and full detail, when space permits).
Click it to copy a snapshot of that session's observed text, including offscreen text,
or press `C` for the selected session while its detail is shown. Copy is not
available in graph-only mode or while detail is hidden. This uses the same terminal clipboard
support as Benchmark Copy. Copy also works during a run, not just after completion;
questions and approval-command panels remain separate. Visible approval controls take
priority over Copy for `C`. While the composer is focused, `C` types normally;
press `Esc` to leave the editor before copying or scrolling the reply with keys.
Usable Sessions and Benchmark Copy buttons match their panel border colour at rest,
highlight on hover, and flash briefly on click or `C`. An unavailable Benchmark matrix
Copy button remains dim. Translations embed the shortcut where
the word starts with C; otherwise they retain a separate `(C)` before the label.
Ordinary Sessions border controls also use the border colour at rest; disabled
navigation is dim, and approval warnings keep their warning colour.
Copy exports the complete sanitized text available in the bounded session preview,
not an unlimited transcript: it cannot recover text omitted by observation limits.
Clipboard contents then follow your terminal and operating system's retention behaviour.
In terminal Sessions detail (split, expanded, or full), drag across visible
output to copy just that selection as plain text, with on-screen line breaks.
The selection flashes briefly and a centred badge at the bottom of the footer
shows how many characters were copied for five seconds. On narrow terminals it
uses the footer row above the shortcuts. A normal click still follows its usual
action.
When Codex marks an answer as hidden, blocked, or requiring a native display
that Codexometer cannot provide, Sessions shows **View this reply in Codex.**
The terminal, history, Copy, and read-only web view use that notice in the
configured language instead of the original text. This applies once Codex supplies the decision; it cannot
recall text already shown or copied while an answer was streaming.

`Left` / `Right` move along **graph ↔ split ↔ expanded ↔ full detail** without
wrapping. Each row retains its own presentation; adjusting one does not resize
other rows. The left half of the combined detail/token area reduces detail and
the right half increases it, including its borders. In full-screen detail the
left half of the background steps back; the right half stays at maximum detail.
Approval buttons and reply editors keep their own actions; clicking the telemetry
box does not change detail. `Esc`, `[×]` or `x` in full detail returns to that
expanded row. Subsequent `Left` presses step back through split and graph.
The old `i` and Enter detail-navigation shortcuts have been removed.

Clickable **[←] [→]** buttons sit at the top-right of each row's rightmost box
(graph or detail), and on the full-detail box. They mirror the cursor keys:
Left is dimmed and inactive at graph-only; Right is dimmed and inactive at full
detail. The **SESSION TOTALS** header also has **[↑] [↓]** session-selection buttons.
Up beyond the first session (or the top of full-detail text) focuses the visible
attention pills first. Left/Right highlights a pill without opening it; Enter
opens its session detail or specific review. The session list enters at the
first visible pill; full detail targets the pill for its current review, skipping
to the summary if that pill is no longer visible. Returning from the summary
never substitutes another pill for a review or pager that has disappeared.
A further Up focuses the summary
categories; Left/Right then cycles
**Sessions (all) → Active → Working → Approval → Input → Check** and filters the rows.
Click a category label or count to select it directly. The selected filter is
underlined; keyboard focus and hover add a theme-coloured highlight. Down retraces
the path through pills to the session list or current full detail, skipping
header levels that are not displayed. The currently open detail remains visible
until a pill is opened or a filter is chosen. Pill keyboard focus is underlined
and tracked by action identity, separately from the current-session marker;
reordering cannot redirect Enter to another pill, and a vanished or hidden pill
cannot be opened. Overflow's More pill is also keyboard accessible. Escape from
the pills returns to the session/detail; Escape from summary filters clears the
filter in the overview, or returns to the existing full detail without changing
it. Composer and menu arrows keep their own behaviour. Empty categories
remain selectable and show an explicit no-results message. Filters update with
live session states and are not persisted across launches.

**Active** includes sessions identified as active by the latest observation,
including working sessions and those waiting for input, approval or their next
turn. It excludes confirmed failures, inferred **CHECK SESSION** entries and
retained inactive rows.
An app-server-confirmed loaded, idle/ready session remains Active even after
five minutes without session-file updates; that confirmation is not carried
forward if it disappears or the daemon disconnects. Without the daemon, the
existing recent-activity and attention signals remain best-effort.
**Working** is narrower: a currently processing turn. Active therefore overlaps
the other categories; the counts are not separate parts to add together.

The summary counts and token totals remain global, excluding dismissed sessions
from state counts but retaining their measured tokens. Attention pills stay
available across filters; opening an excluded session clears the filter to keep
its row accessible. **Close All** and **Clear Check** only dismiss matching,
non-dismissed sessions; `--confirmation require` adds confirmation. Filtering never stops telemetry
collection or changes the Zero baseline. Dismissed sessions are skipped, and Down is disabled at the last
matching session.
These up/down session-selection buttons disappear in full detail, where Up/Down scroll the text.
On narrow boxes, arrow buttons are omitted if they cannot fit; keyboard and
background half-click navigation still work. Cycle and Close retain priority.
The global **C(Y)CLE** (`y`) button first brings mixed listed rows to the most
detailed current overview layout, then cycles them together through **graph only →
split detail/graph → wide detail → graph only**. It includes matching rows off the
current page, leaves filtered-out or dismissed rows unchanged, and never opens
full-screen detail. Full detail and focused editors retain their own keys.
Cycling clears listed rows’ individual layout overrides and pending interaction
state, preserves selection and ordinary drafts, and does not mark replies read. The chosen
global default also applies to newly observed rows and survives restarts.
While typing, arrows move the text cursor,
Enter submits, and `Esc` leaves the editor first. Approval controls remain
exclusive to the current target.

An **attention strip** beneath the summary provides direct links to visible
sessions, ordered **Approval → Input → Errors → quota-threshold reviews → Turn Complete → triggers**.
Approval, input and error pills
use the theme's warning colour; completed turns use a quieter, non-bold theme-primary
colour to mean “your result is ready”, not “a reply is required”. Completion pills
disappear when work resumes, the completion state clears or the session is dismissed.
Working badges use success green with a blinking ball; Turn Complete badges use
the theme's primary colour with a steady ball, matching the completion pills.
Selection accents the row frame without changing these status colours.
Click a button to select that exact session and open full detail, including
when another session's detail is already open. It only navigates: it never sends
a decision or prompt. Switching clears the previous draft, armed confirmation
and scroll position. Clicking the session already open in full detail leaves its
draft, confirmation and scroll position intact. CHECK* sessions do not appear as confirmed requests here.
Labels put the state first, followed by the same short session ID used in the row
border and its directory, for example **[TURN COMPLETE S79SD // projects]**.
The ID stays stable when other pills arrive or change state; it is not a priority
number or keyboard shortcut. On the full-detail page only, the open session's pill
is marked with **>…<**, for example **>[TURN COMPLETE S79SD // projects]<**.
Marker space is reserved on every session pill in full detail so switching sessions
does not shift neighbours or change compression. Hover retains its separate
status-coloured inversion, and both marker cells are clickable. Sessions without
a pill do not cause another session to be marked. Overview pills remain unchanged,
without markers or reserved marker space.
The strip chooses the least compressed format that
fits all pills: full labels, omit `//`, progressively shorten the longest session
names (or directory fallbacks) with `…`, omit names only when useful excerpts
cannot fit, then shorten Turn Complete
to **DONE** (translated). The short session ID is always retained. If the compact
labels still do not fit, the strip uses overflow paging; unusually long translated
states are shortened only as needed. Expanding the terminal restores fuller labels.
Full detail identifies the target. A single navigation row is reserved even when there are no requests,
so attention arriving or clearing does not shift the session list.
A blank row above and below the strip makes the pills stand out only when each
visible session would still have at least 11 rows after padding. More sessions
or a shorter terminal remove that padding. Full detail uses its own threshold:
at least 33 detail-panel rows must remain after the summary, pill row and padding,
while also protecting composer controls and useful text space.
**[+N →]** pages through additional sessions. Very short terminals reclaim this
row to protect session content. Failed observation
suppresses these links until live readings return.

On tall terminals, full detail retains the summary and attention strip. When
space becomes limited, the summary disappears first, then the attention strip.
The budget reserves the actual approval/composer control rows and useful text
space; long drafts, wrapped controls and translated labels are taken into account.
In full detail, clicking the composer, the dark blank row directly above it, or
the hint row below it focuses the editor without sending text. The bottom border
still accepts focus clicks outside any buttons. Footer and approval controls keep
their existing behaviour.
The overview keeps its compact summary and reserves one attention row to preserve
session content. Existing footer, approval, dismiss and editor click targets use
the same layout as rendering. Keyboard navigation and approval confirmations
remain unchanged.
The initial keyboard target is the explicitly selected session, otherwise the
most recent approval-gated session with context, otherwise the first session
with context. Once expanded, the target is pinned and kept on screen: newer
approvals cannot silently switch the session behind the buttons. Clicking
another row's detail/graph area explicitly changes the target. Switching context levels
clears unsubmitted approval confirmations. Hiding previews or dismissing the
target clears its expansion.
When a row is explicitly selected, `Left`/`Right` targets that row even if it has
no context yet, rather than falling back to another session.
Moving the selection preserves other rows' chosen presentations, but clears the
previous target's pending confirmation. Only the current target can expose
approval controls, even when several rows have full-width detail. With no
selected row, the default targeting described above applies.
Outstanding requests take priority over ordinary activity when linked agents
share a root row, and the source ID identifies the actual member.

**Replies and follow-ups (shared app-server only):** the selected wide inline
row offers a follow-up composer when the complete context fits, as described
above; structured questions use full detail. Full detail reserves a
compact prompt at the bottom when a loaded session is idle (including **TURN
COMPLETE**), or has a supported blocking question. Click the input line or press
`Enter` to focus it; type your text, then press `Enter` to submit. Dashboard
hotkeys become ordinary letters while typing. `Esc` leaves the editor without
sending; press it again to return to the expanded row. Cursor editing, Unicode
and bracketed paste are supported; pasted newlines are preserved and never
submit. Text wraps automatically and the editor grows upward, reducing the
scrollable context area above it. Once it reaches the available height, the
editor scrolls internally without truncating the draft; deleting text shrinks
it again. Enter still submits rather than inserting a newline. This is a text
editor, with the catalogue-backed slash-command subset described below. Secret answers retain a single-line
masked password field.

**Slash commands:** local `/usage`, `/copy`, `/theme`, `/exit`/`/quit` and
`/statusline` work without a shared Codex daemon. Read-only browser full detail
offers these through **/ COMMANDS**. Live session-setting commands require the
shared app-server and writable browser control. Type `/` in the ordinary composer
to see a vertical popup with supplied help. Typing `/mo` filters to matching commands;
the popup shrinks as candidates drop out without moving the composer. Longer
lists scroll within the available space (arrows or mouse wheel in the terminal).
Up/Down selects, Tab completes the name, Enter opens its options and Escape
dismisses suggestions while retaining the draft and typing focus. Suggestions
are filtered locally. Codexometer warms command catalogues in the background as
connected sessions are discovered, retaining the submenus already fetched during
discovery and any deeper levels visited afterwards in a
bounded, in-memory tree shared by the terminal and web backends. Cached levels
can be reused for up to two minutes; connection, directory, name and model-setting
changes invalidate the affected metadata. The terminal opens warm menus immediately.
Local display commands remain available while initial discovery is running.
Explicit **Refresh** bypasses the cache, and applying a setting always validates
fresh server state. Nothing is written to disk; restarting clears the cache.
Suggestions also work in a selected wide terminal session row when space permits.
In terminal full detail, pressing
`/` also focuses the composer and starts this expansion when a composer is
available; read-only sessions retain a command picker for local display settings.
Submenus stay in that same expanding list above the command line: type to filter
the current level, Up/Down selects, Tab completes and Enter drills in or reviews.
In both session-list and full-screen detail, the list fits its contents, including
previews and controls, up to the width of the surrounding detail pane. Text that
still cannot fit is shortened with an ellipsis. Width updates on resize.
**Alt+Left** or the **Back** button returns one level (Left/Backspace also works
when the option filter is empty). **Escape** closes the list, retaining the draft
and typing focus. Back from a rename or directory review restores the edited
argument in the composer. Speed menus
initially show all options: Up/Down highlights a choice, and **Enter APPLY** or
clicking an option applies it. Highlighting alone never changes a setting.
The separate **CURRENT** marker identifies the
existing speed; the highlighted choice uses bright text without a reversed background.
The action line shows the current next step. Permission changes, directory changes
and unknown actions retain **Enter REVIEW**, then **C CONFIRM**, by default.
Model/reasoning and Plan settings blocked during an active turn show
**WAITING FOR IDLE**, with **Ctrl+R REFRESH** in the terminal composer
(**F REFRESH** in the read-only picker) to read their availability again;
speed changes are available during a turn and are sent on explicit selection,
without a local queue. They configure subsequent turns, not a request already in flight.
Native permission changes also target subsequent turns and can be sent during
work, but not while human approval/input is pending, including when approval
tracking has overflowed. `/approve` switches to a full scrollable denial review
before consent, rather than truncating the action and rationale in this popup.
**HELP** identifies genuine browse-only entries. Merely navigating or changing
the highlight sends no settings update. Buttons
are clickable. Writable web mode exposes the same catalogue through
**/ COMMANDS**, with the same composer suggestion shortcuts.

**Local commands — no shared daemon required.** These are also available in
read-only browser mode, except for the terminal-only `/commands` shortcut.

| Command | Behaviour |
| --- | --- |
| `/usage` | Choose **View analytics** or open the reset inventory; `/usage daily`, `/usage weekly` and `/usage cumulative` go straight to a chart. Reset redemption stays terminal-only and requires separate confirmation. |
| `/copy` | Reuse the selected session’s Copy action, copying the full observed reply/activity text. Ineligible or missing text gives feedback. |
| `/theme` | Choose and save a Codexometer display theme; terminal picker or existing browser theme selector. |
| `/exit`, `/quit` | Quit the Codexometer terminal interface; in the browser, leave session detail for Sessions. Codex sessions and the browser server continue running. |
| `/statusline` | Choose and reorder detail-footer fields with a live preview. In the terminal, the same selection also prioritises the values in each session's left-hand telemetry box. |
| `/commands` | Open the terminal command catalogue, including local commands. Typing `/` also opens suggestions. |

**Connected-session commands — shared app-server required.** Availability depends
on the installed server and session state; unsupported or empty catalogues are
omitted. Changes require explicit selection and, in the browser, opt-in writable
mode. By default, reversible session-local changes, pausing a goal and verified
permission narrowing do not need a second confirmation. Broader or uncertain
permission changes, directory changes and unknown actions remain guarded.
The [confirmation policy](#confirmation-policy) can require review for every
substantive change or skip extra review except quota-reset redemption, granting
folder trust and granting Full Access. Native
denial retries still open their full inspection view before an explicit Apply
action, including with `--confirmation none`.
Browse-only entries do not execute tools or change configuration.

Type a space after a command with a parameter menu to open that list immediately;
further typing filters that level, without sending anything. For example,
`/goal resume` matches **Resume goal**, and `/goal budget` matches **Token budget**.
The same live tree supports typing through model/reasoning levels as well as
step-by-step selection. Free-text editors retain their input; opening a parameter
list never bypasses the normal explicit selection or confirmation policy.
Local actions such as `/quit`, `/usage` and `/copy` still require Enter or a click.

On Codex 0.169+, model/reasoning and advertised speed options are requested
from the selected session's saved model provider, not the daemon's default.
Provider changes invalidate cached options and previous reviews. Quota-threshold
updates are also validated against each target's provider and never switch
providers. If loaded providers disagree on a speed alias such as "Fast", the
shared threshold review fails explicitly; use an advertised tier ID supported
by all target providers rather than guessing. An unavailable provider catalogue
is not replaced with the default provider's catalogue. Older servers retain
their existing default-catalogue behaviour; use 0.169+ for provider-scoped discovery.

Codex's attached side-chat relationship is retained separately from spawned-agent
lineage. Side chats remain independent session rows; attachment alone never
combines their token counts or approvals with another session. The optional
per-message `contentTokenCount` in newer completion events is not billed request
usage and does not change token totals, quota learning or API-EQ calculations.

| Command family | Live options and behaviour |
| --- | --- |
| `/cd` | Change the selected session’s directory after review and confirmation while idle and with no queued messages. Absolute, session-relative and `~/` paths are supported; success is verified from running configuration. Retains thread ID/history; does not reproduce native project-config reload/fork. |
| `/cwd`, `/pwd` | Read-only aliases showing the running session’s current directory, including during active turns. |
| `/resume` | Search, preview and resume saved sessions on a shared Codex 0.170.0+ app-server signed in to ChatGPT. `/resume <name>` filters the picker; `/resume <full-UUID>` targets the exact session using the usual resume confirmation policy. Browser preview is read-only; resuming requires write mode. |
| `/subagents` | Inspect linked agents and their attributable completed turns without changing the parent composer or approval target. |
| `/ps` | Show and refresh the connected session’s background terminals. This is read-only and does not stop processes. |
| `/rename` | Edit the selected session’s saved name and apply it without a second confirmation by default. Uses Codex’s name API; works during an active turn and does not send a prompt or change model settings. |
| `/goal` | Inspect this session’s objective, official goal state and token budget/usage. Set an objective, edit it, pause, resume or clear it. Native forms `/goal <objective>`, `/goal edit`, `/goal pause`, `/goal resume` and `/goal clear` are supported. The Budget option (also `/goal budget <positive integer\|unlimited>`) changes the total goal-token budget. **Resume after quota recovery** arms a one-shot trigger for that goal. Pausing applies immediately in Balanced mode; other mutations require confirmation by default. |
| `/model` | Advertised models, their descriptions and supported reasoning levels. Also accepts `/model [model-id] [--reasoning=<level>] [--speed=<tier>]`. `standard` is always accepted; other tiers, including `flex`, must be advertised for the target model. Apply settings for subsequent turns, even during an active turn. Switching models without an explicit speed clears the previous model's speed override. |
| Advertised speed commands, such as `/fast` | Show the default speed and every advertised tier in one list, initially highlighting the current speed. Up/Down highlights; **Enter APPLY** or clicking a choice applies it without a second confirmation by default. IDs and descriptions come from the current model's catalogue; no tier IDs are guessed. The changed speed is verified before success is reported. |
| `/plan` | Switch an idle session directly into native Plan mode. Use `/plan <prompt>` to send a prompt in Plan mode in one request. Requires the shared server to advertise Plan mode. |
| `/permissions` | The same starter choices as Codex CLI: **Ask for approval**, **Approve for me**, **Full Access**, **Read Only**, then any custom profiles. Availability follows Codex's requirements. Also accepts `/permissions <profile-id> [--approval-policy=<policy>] [--reviewer=user\|auto_review]`. Changes are verified against the running session. |
| `/approve` | Review a recently observed native Auto-review denial and record consent for **one retry of that exact action**. It does not run the action directly; the retry still passes through Auto-review. |
| `/skills`, `/apps`, `/mcp`, `/hooks`, `/experimental` | **Browse-only** live inventories and supplied help, including MCP tool descriptions. Invoke/configure these through Codex. |
| `/help` | Available command families. Unsupported or empty catalogues are omitted. |

The model picker follows Codex's live catalogue, not the pricing table. For
example, GPT-6.3 Astra appears when your account and workspace have access and
your ChatGPT-authenticated Codex CLI is
[0.177.1 or newer](https://help.openai.com/en/articles/20001275-chatgpt-work-and-codex).

**Native Auto-review:** choose **Approve for me** in `/permissions` to use
workspace permissions with Codex's native reviewer, or **Ask for approval**
to use workspace permissions with human review. Like the Codex CLI, the picker
only shows **Approve for me** when `guardian_approval` is enabled. Managed
requirements can make a displayed choice unavailable. To apply a specific
profile, policy and reviewer, use inline arguments, for example:

```text
/permissions :workspace --approval-policy=on-request --reviewer=auto_review
```

Profile IDs are checked against the live catalogue. Quoted arguments and native granular policy JSON are
accepted. The menu spells out which kinds of approval **prompts** a managed
policy enables or disables; enabling a prompt does not grant permission.
Profile, policy and reviewer changes target subsequent turns. An
acknowledgement alone is not success: Codexometer reads back the requested
settings. An unconfirmed update is not automatically retried.

The terminal row and browser context show `DEFAULT REVIEW // HUMAN` or
`DEFAULT REVIEW // AUTO` when Codex reports the session default. Connected-app
tools can have their own reviewer in Codex 0.172+; this label does not identify
the reviewer for a particular request.
During native assessment, the working badge becomes **AUTO REVIEWING**; detail
keeps the command and its justification separate from Codex's verdict and rationale.
Decision and risk share a line when space permits; full detail also shows Codex's
assessment of user authorisation when reported. Terminal and web attach a verdict
to the command only when its native identity matches. It clears as work moves to
another command or the turn ends; an old denial can still be inspected via
`/approve`, which shows the action fields, risk, rationale (when reported),
and one-retry scope before you consent. Private Guardian thread output is never treated as the conversation's
last reply. Its tokens still appear in Sessions; confirmed ChatGPT plan reviews
do not consume quota. Only a native review event—not JSON
extracted from a reply—supplies a verdict. This is informational, not a request for you to click
Approve. Actual mandatory human checkpoints keep their normal controls and pills.
Auto-review consumes model resources and is not a guarantee that only low-risk
actions can pass: Codex owns the policy and final decision.

Assessment display and `/approve` are scoped to the root thread represented by
the session row; linked-agent assessments are not attributed to that root.
`/approve` retains up to ten recent, fully representable denials **per thread,
in memory for the current shared-server connection**.
The connection admits at most 256 review ledgers without evicting spent-consent
history to make room for another thread. Denial consent in the terminal opens a
full scrollable review rather than a truncated composer popup, even with
`--confirmation none`: the next explicit Apply action records consent. Writable
web likewise exposes the full denial before allowing consent. Editing a browser
permission command invalidates its prepared review and requires fresh review of
the edited arguments. Read the complete action
and rationale before recording one retry. This is native consent context, not
direct execution or a policy override; a critical denial can still be denied.
Sent or uncertain consent is removed rather than automatically retried, and
mandatory human requests cannot be answered by this command. Older servers keep
profile-only controls when reviewer metadata is absent. Read-only web mode shows
review telemetry but never enables these mutations; writable web uses the same
fresh-menu validation and native requests as the terminal.

**Session goals:** a connected shared app-server with its goals feature enabled
is required. Goal status appears directly below the configured statusline fields
in session rows; full detail places it right-aligned on the bottom border before
COPY and other controls, when space permits. Web shows the same per-session state
below row metadata and in the detail footer. **PURSUING GOAL**, **GOAL STALLED**,
**GOAL PAUSED**, **GOAL USAGE LIMITED**, **GOAL BUDGET LIMITED** and **GOAL COMPLETE**
come from Codex—not inactivity guesses—and do not replace WORKING, approvals or
TURN COMPLETE. Unavailable refreshes mark retained observations **GOAL STALE**.
Terminal goal labels include Codex's reported pursuit duration when it fits,
for example `PURSUING GOAL // 1d 1h 23m`. Zero units are omitted; less than a
minute is shown as `<1m`. The full statusline and footer controls take priority:
the duration is omitted first, then the goal label if it still cannot fit,
rather than shortening the statusline to make room. Stale observations do not
show a duration. This is accumulated wall-clock pursuit time recorded by Codex
(including tool execution), not time
since the goal was created or a model-only thinking timer. It updates when Codex
reports accounting progress, not on a locally invented ticking clock. Codex
retains its goal accounting across Codexometer restarts; replacing the goal
resets it.
Use `/goal` for the objective and counters. Linked agents do not inherit their
parent’s goal label, and goal observations are not persisted by Codexometer.
The menu shows one compact overview: **Create goal** when empty, or **Edit
objective** to preserve its state and **Replace goal** to start pursuing a new
objective (retaining the budget). Current and proposed values stay separate in
the confirmation review.

Creating or resuming an active goal can start work immediately and consume quota,
even while the session was idle; updating an active objective can guide a running
turn. Editing a paused/stalled goal retains its state; editing a completed or
budget-limited goal reactivates it, matching Codex CLI. Pause/clear stop continued
pursuit but do not interrupt a turn already running. The budget is a **total
goal-token budget**, not an account spending limit; omitted budgets are retained,
and `unlimited` explicitly removes the goal budget. Codexometer accepts objectives
up to 4,096 characters and positive budgets up to 9,007,199,254,740,991; Codex can
impose further limits. Every mutation is session-scoped, freshly revalidated and
verified after acknowledgment, with no automatic retry. Pausing needs no extra
confirmation in Balanced mode and reports if it cancels a pending scheduled
resume. `--confirmation none` skips extra goal confirmations; read-only web mode
never enables goal writes.
Older/unsupported servers omit the live `/goal` family rather than simulating it.

<a id="resume-goal-after-quota"></a>

**Resume after quota recovery:** Open `/goal` in Sessions and choose this option
while the goal is **PURSUING GOAL** or **GOAL USAGE LIMITED**. Confirm to arm a
one-shot trigger in terminal **FOLLOW-UPS** or writable web session detail. If
the goal is still active, the trigger first waits for Codex to report a quota
stop on that same goal, then for a newer quota reading. If Codex already
reported that stop when you armed it, the next quota reading can release the
trigger without another stop. In either case, resuming requires fresh quota with capacity in all observed
windows, no reported spending block, the same signed-in account and workspace
(when Codex reports a workspace ID), and an eligible
idle session connected to the shared app-server. The latest turn must confirm
a quota stop, from a live event or a bounded history read after reconnect.
API and gateway spend caps or an unverified stop reason do not release the
trigger. Resolve the provider or gateway limit before resuming manually. A
predicted reset time is not enough. When Codex returns its ordinary-usage signal,
an explicit allowance is required; a blocked or unknown result keeps the trigger waiting. Older responses
that omit the signal use the quota windows and limit flags. The resume uses
normal quota and never redeems a reset or buys credits.

The trigger shares the session's one scheduled follow-up slot and cannot
overwrite a saved message. Cancel it from its entry; it cannot be edited or
sent early. The ordinary composer remains available when the session can accept
text. Changes to the goal's objective or budget, clearing or replacing it,
pausing it, manually resuming after a quota stop, completion, a stall, a goal
budget stop, or a detected account change disarm the trigger. A stale reading
or disconnection only defers it. Keep Codexometer running: quitting drops the
trigger, and a stop and recovery that both happen between observations can be
missed. Codexometer checks the goal again immediately before resuming, but the
app-server has no atomic “resume only if unchanged” operation; avoid editing
the same goal simultaneously in another client. If the outcome of a resume is
uncertain, check Codex; Codexometer will not retry it.

On Codex 0.166.0, `/hooks` queries the selected loaded thread, including hooks
from its execution environments, and identifies their environment when supplied.
Older servers retain directory-based discovery. A real thread/permission/transport
error is not silently replaced with a different inventory, and a successful empty
thread inventory remains empty rather than falling back to directory hooks.
Plan changes remain guarded by idle-state checks. Model/reasoning selections can
be set during work; they do not change the running turn or broaden permissions.

The detail footer uses theme-highlighted text in the bottom border in terminal mode, and
the last line of full session detail on web. Its default fields are observed
model/reasoning, speed, total session tokens (including linked agents) and
directory. `/statusline` also offers model alone, reasoning alone, session name,
full session ID, observed state, linked-agent count and context source. Missing
values are omitted. In terminal session rows, selected fields appear in the same
order, in bold, below the essential state badge. Each row uses its own session's
values, not those of the selected session. Lower-priority quota, activity and
latency information uses any remaining rows; configured values are never replaced
by pagination hints. An explicit empty selection restores the usual telemetry
priorities while hiding the detail footer. This is Codexometer's supported field set; the Codex CLI's
own client-side picker is not dynamically exposed by app-server.

In the terminal, **Space/Enter** toggles a field, **Left/Right** changes its order,
**C** applies and **Escape** cancels. Selecting no fields hides the footer. Web
uses checkboxes, ordering buttons and Apply/Cancel, also available in read-only
mode through the `/statusline` footer button. Selections persist in Codexometer's
existing `preferences.json` on terminal and browser local storage on web; these
are display preferences and do not modify Codex CLI configuration. Terminal
footer text shortens to fit and leaves the Copy button in place. A blank row
separates a visible terminal status line from the global footer; very short
terminals omit the status line and gap to preserve the composer and controls.

The terminal `/statusline` checkbox list uses the same composer expansion, but
deliberately does not filter: **Up/Down** selects, **Space** toggles, **Left/Right**
reorders and **Enter** applies the local display preferences. Escape discards
unapplied changes. Other menu levels keep help subdued on one line, shortened
with an ellipsis when needed. By default, reversible settings use **Enter APPLY**,
while guarded changes use separate review and **C CONFIRM**. With
`--confirmation require`, reversible settings also use **Enter REVIEW**, then
**C CONFIRM**; `--confirmation none` skips extra review except where confirmation
is mandatory, such as granting Full Access. Shrinking the terminal
cannot activate a hidden control. The composer and conversation remain in place through
all levels, including in a wide session row. `/commands` also opens the root
list, including local commands without a shared daemon.

In terminal command menus, **Escape** dismisses the command layer without leaving
the selected session detail or discarding its composer draft. Recognised held-key
repeats and rapid Escape bursts immediately after dismissal are absorbed instead
of reaching the composer’s interrupt action or session-list navigation. Terminals
without key-release reporting use a brief quiet period; another key, a click, or
an observed Escape release restores ordinary navigation immediately.

Codex does not expose a general slash-command discovery/execution API. These are
explicit adapters to supported app-server catalogues, not a reproduction of
every CLI command. Live options and help are discovered from the server and
cached in memory as described above, not hard-coded or persisted to disk;
installed-server support determines what appears. Plugin lifecycle
actions are excluded because installation, authentication and configuration
review flows are not implemented. Experimental flags are browse-only because their mutation
scope is process-wide rather than session-local. See the official
[app-server API overview](https://learn.chatgpt.com/docs/app-server#api-overview)
for the upstream catalogues.

Renames require a loaded session and revalidated options; a concurrent rename or
reconnect invalidates the old choice. The updated name appears on the next telemetry refresh.

Codex session-setting changes require a loaded session. When the selected policy
requires review, confirmations expire after 30 seconds. Speed-only changes can be sent while working or waiting for an approval;
Plan settings still require idle and no pending approval. For `/model`,
Codexometer rechecks the loaded session, provider, model/effort catalogue and
original settings, then sends one native settings update without waiting for
idle. **MODEL SET // NEXT TURN** means Codexometer verified the new session
setting in Codex. The running turn keeps its model, and closing Codexometer
does not undo the verified setting. Nothing is added to the follow-up queue.
Concurrent settings conflicts and failed or unconfirmed writes are not retried
automatically; check Codex before retrying. Native
permission changes can be queued during work for subsequent turns, but not while
a human request is pending. The command and options
are revalidated before sending; stale connections and changed options fail closed.
A normal turn start/completion does not invalidate a speed or model confirmation, but changed
model, reasoning or speed settings do. A successful
request is an acknowledgement, not a claim that a subsequent turn has already
used the setting. Successful confirmations close the menu and return focus to
the composer with a success notice; reopening fetches fresh options. Failed
confirmations retain the draft and error context. These changes do not modify global defaults, and automatic
quota thresholds may later supersede model settings. Uncertain requests are
not retried automatically. Read-only web mode offers no command-control endpoint.

### Confirmation policy

Codexometer uses a balanced confirmation policy by default. Explicit one-time
approvals, replies, ordinary queue edits, Close All, `/rename`, model/reasoning
selection, advertised speed changes such as `/fast`, `/plan` (with or without a
prompt), and `/goal pause` apply immediately. Pausing a goal reports if it also
cancels a pending scheduled resume.
They still require an explicit action and a fresh, valid session capability.

Selecting an already-active `/permissions` preset does nothing. Switching to a
known narrower sandbox applies immediately only when the approval policy and
reviewer do not make it easier to gain additional access. Broader or uncertain
permission changes, `/cd`, quota-profile changes, native
queue deletion, scheduled follow-ups and Send now, and broad/external benchmark
launches keep their review steps. Terminal schedule forms retain their explicit
Confirm Schedule / Save Changes action. Settings affect subsequent work; model
and speed choices can affect quota consumption or API cost.

| Setting | Behaviour |
|---|---|
| Omitted | Balanced default: confirm higher-impact actions. |
| `--confirmation none` | Skip extra confirmations, except quota-reset redemption, folder trust and Full Access. Native denial inspection still precedes an explicit Apply action. |
| `--confirmation require` | Confirm every substantive action; navigation and viewing stay immediate. |

```sh
codexometer --confirmation none
codexometer --web --web-control --confirmation require
```

**Quota-reset redemption, granting folder trust and selecting Full Access always require confirmation.** Strict
mode also reviews ordinary terminal replies, active-turn steer/queue/interrupt
actions, queued-message edits and trigger deletion. Reviews bind the exact target,
payload and live capability, expire, and can be cancelled without discarding the
draft. Secret answers remain masked during review. Approve Once is listed first
when Codex advertises it; reusable grants are never invented or substituted.

The policy is launch-scoped, is not saved in preferences, does not enable browser
writes without `--web-control`, and is not forwarded to Codex. It never selects an
action or automatically approves an incoming request. Codex permissions, fresh
state checks, one-use capabilities and replay guards remain active. The browser
retains server-side prepare/commit validation even when one explicit click completes
both phases. Failed or uncertain writes are never automatically retried.
Recognised key-repeat events cannot submit or confirm actions. On terminals that
cannot identify held-key repeats, tap action keys rather than holding them. The
old `--no-confirm` flag has been removed; replace it with `--confirmation none`.
Use `--confirmation balanced` to select the default explicitly.

**Slash-command audit and roadmap:** the [support inventory](docs/slash-command-support.md)
tracks Codexometer's support against the pinned Codex CLI 0.172.0 registry.
It separates delivered controls from proposed work. For example, `/ps` lists
background terminals, but `/stop` is not implemented. Commands such as
`/compact`, `/fork` and `/review` have server APIs but still need Codexometer
workflows. Native display commands need local UI implementations.
The pinned native registry, rather than an assumed exhaustive published list,
defines the inventory; actual visibility also depends on platform and features.

`/cd` requires an existing local directory and no queued messages. Confirmation
rechecks the target (including symlinks), current running directory and session
state. Codexometer sends only the thread ID and directory; native server
directory/environment and permission validation remains authoritative.
The native CLI’s project trust/configuration reload and conversation-fork workflow
is not performed; use native `/cd` for that full transition. `/cwd` and `/pwd`
read running configuration rather than captured thread metadata. Failed or
unconfirmed directory updates are not reported as completed or retried.

Slash commands cannot be sent, steered, queued or scheduled as ordinary prompts.
Use `//` to send a literal leading slash (for example `//tmp/file` sends
`/tmp/file`). Structured question answers are unaffected. API help is shown in
the language supplied by Codex; new command-browser explanatory text is English.

In terminal **full detail**, or the **selected wide detail row** when its context
and composer fit, a live **WORKING** turn also offers a composer once
its turn ID has been observed. Only the selected row accepts input; switching
sessions retains a separate in-memory ordinary draft for each session; returning
restores it without sending or focusing the editor. Drafts are lost on exit;
secret/question answers and in-flight submissions are not saved as drafts.
The full-detail border shows the short session ID and name
(directory fallback for unnamed sessions); full IDs remain in secondary metadata.
Switching between wide-row
and full-screen detail for the same session
preserves the draft and releases typing focus; click the composer or press Enter
to continue editing. The animated progress dots sit above FOLLOW-UPS when the
queue is visible, or directly above the input otherwise. While the editor is focused, **Enter steers the current turn**,
**Tab queues the message for the next turn**, and **Esc requests interruption**
without discarding the draft. **Ctrl+C** leaves the editor without interrupting;
Esc outside the editor keeps its normal back-navigation behaviour. Once idle,
Enter sends a normal follow-up. A working-to-idle transition preserves the
draft but never submits it automatically; a key arriving during that transition
is consumed so it cannot accidentally change meaning. Approval and question
controls retain priority over the ordinary composer.

Queuing uses Codex's experimental `thread/queue/add` API, not Codexometer's timed
scheduler. Codex owns queued-message storage and dispatch, so queued messages
may survive closing Codexometer. A **FOLLOW-UPS** panel above the composer combines
native messages (**QUEUED**) and local **SCHEDULED** triggers
(**AT …** or **AFTER QUOTA REFRESH**). A thin divider and subtle theme tint
separate the panel from the conversation; keyboard selection adds a brighter
row and arrow marker without using approval-warning colours. Scheduled entries aren't numbered as queue
positions: their eligibility, rather than their position in this list, determines
when they run. The panel remains visible during work and ordinary approvals,
above the approval controls when those replace the composer. Quota-threshold
reviews remain isolated. Empty panels disappear unless the queue is unavailable; wide session rows show one
preview at a time, while full detail shows more entries as space permits.
Successfully sent steering also appears here as **STEER SENT** until a live
completed user-message event echoes that submission's unique client ID (or a
positively newer turn supersedes it). Matching **CURRENT TASK** or
**LATEST GUIDANCE** text alone is not confirmation. The event proves that Codex
incorporated the message into the conversation, not that the model obeyed it.
Confirmation metadata remains separate from the displayed text, so a linked
agent's approval or error cannot hide the root's completed-steer signal.
If an older server does not echo client IDs, receipts remain conservative until
a positively newer turn is observed.
These are read-only receipts, not queued work:
they have no edit or cancel buttons, survive switching sessions within this run,
and are never resent automatically.

Use the mouse wheel over the panel, or **Alt+Q** then **↑/↓**, **Page Up/Down**,
to browse. **Enter/E** edits, **X/Delete** requests deletion, and **Esc/Tab** leaves
queue keyboard focus. Editable entries also have clickable **EDIT** and **×** buttons;
native deletion requires confirmation. Scheduled **NOW** retains its separate
confirmation. Editing a native message does not pause Codex's queue. Its original
ID and contents are rechecked; an already-started/deleted message is never recreated.
The API has no compare-and-swap edit condition, so avoid editing the same message
simultaneously in multiple clients. Messages with attachments or unsupported
content can be deleted but must be edited in Codex to avoid losing their content.
The native list refreshes every two seconds while selected, with queue-change
notifications invalidating the refresh delay. Failed refreshes mark existing
previews unavailable and disable their actions, and also show an unavailable
indicator when no earlier preview exists. Successful submissions immediately show
an **ACCEPTED // CHECKING QUEUE** receipt while a fresh server list is requested;
this receipt has no edit/delete actions and disappears on reconciliation if the
message has already started. Long context in a wide row retains a compact queue
header; click it or press **Alt+Q** to open full detail. Local triggers still work without
native queue support and remain memory-only: quitting cancels them.

If the daemon lacks the native API, the action reports an error and
retains the draft—there is no silent local scheduling fallback or automatic
retry. These active-turn controls are currently terminal-only; browser controls
continue to offer idle follow-ups and explicit approvals/questions.

For a question with multiple parts, `Enter` records each answer locally; only
after the last answer is the complete response sent. Use `↑`/`↓` to select offered
choices. Custom text is accepted only if the question permits it, and secret
answers are masked. Unsupported or ambiguous simultaneous requests remain
**REPLY IN CODEX**. Approval requests retain their explicit decision buttons;
typing is not a substitute for approval.

An idle follow-up starts a new turn in the displayed root CLI session using its
existing configuration, without changing its model, working directory or
permission policy. A pending question is answered on its exact source thread,
which can be a linked agent. The editor shows the target thread or question.
Drafts are memory-only, bounded to 4,096 characters per answer, and discarded
when leaving detail, hiding context, or when the request/connection changes.
Submitted text is sent to Codex and can become part of its normal session history.
Drafts are never submitted automatically. Explicitly queued messages are
dispatched by Codex when eligible.

Capabilities are one-use and connection-bound. Follow-ups recheck the live idle
state immediately before `turn/start`, and pending answers use their original
JSON-RPC request and question IDs. The protocol has no atomic “start only if this
completed turn is still current” condition, so avoid submitting in Codex and
Codexometer simultaneously. Failed or ambiguous sends are never automatically
retried: check Codex first. Local-only, disconnected and very small views
do not offer an editor; use Codex itself in those cases. Codexometer does not
detect the CLI's visual keyboard-focus state or type into its terminal.

**Command approvals (shared app-server only):** the detail page shows the reason,
command and working directory. The full detail view presents distinct justification, command,
working-directory and persistent-rule sections, with themed headings, muted
metadata and blank separators. Commands retain their line breaks and are
visually marked with a vertical rail. Formatting uses validated structured
fields rather than guessing command boundaries from the justification. Legacy
or incomplete requests retain their original bounded text.

**Terminal-input approvals (shared app-server):** before Codex sends input to an existing terminal, review its terminal ID, start directory, optional environment, and the exact input. Input is quoted with visible escapes so newlines, control keys and hidden characters cannot disappear in either interface. **SEND INPUT ONCE** and **CANCEL INPUT** act on the original request and are immediate by default; `--confirmation require` adds confirmation. No session-wide or persistent stdin grant is offered. Requests that also ask for unsupported additional permissions remain in Codex.

**Managed network approvals (shared app-server):** review the requested host and protocol in the terminal or writable web UI. Codexometer offers only Codex’s advertised choices, including one-time access, a conversation grant and persistent host allow/block rules. Both persistent allow and block rules require confirmation by default. Missing or unsupported destination details still require review in Codex.

**MCP/app tool approvals (shared app-server):** the terminal and writable web
interface show the MCP server, tool/app metadata, request message and
supplied arguments (or an unavailable marker when Codex omits them). Message-only tool approvals offer **APPROVE ONCE**,
**ALLOW FOR SESSION**, **ALWAYS ALLOW TOOL**, and **CANCEL TOOL CALL**, with reusable
grants included only when Codex advertises those scopes. One-time approval and
tool cancellation are immediate by default; session/persistent grants require
confirmation. The launch confirmation policy applies. Each action answers the
original MCP request once; cancellation uses the MCP cancellation action rather
than a command's reject-and-stop decision. Read-only web shows the same review
without enabling decisions. General forms, URL authentication and device
verification remain visible for handling in Codex. Missing turn/item IDs and
connector payloads without a separate tool name are supported; no identity is
guessed from the request prose.

**Managed human approvals (Codex 0.167+):** a managed command policy can require
fresh approval each time, even when ordinary approvals have been saved or
reviewed automatically. The terminal and writable web mode offer **APPROVE ONCE**,
**DECLINE**, and **REJECT & STOP TURN**, with a **HUMAN APPROVAL REQUIRED** label.
Session-wide and persistent grants cannot satisfy these checkpoints. One-time
decisions are immediate by default; `--confirmation require` adds a review step.
Every request still needs an explicit human action. Passive observation and
read-only web mode do not advertise support for answering these checkpoints; use a capable native Codex client there.

**File-change approvals (shared app-server only):** proposed additions, deletions
and updates are shown as scrollable patches, with file paths, rename destinations,
old/new line numbers and green additions/red removals. An overall `+N / −N`
summary counts added and removed source lines across all proposed files (not
wrapped display rows or patch headers). Full detail retains the
preceding commentary and justification. The terminal and writable web interface
offer **APPROVE ONCE**, **DECLINE**, and **REJECT & STOP TURN**. These decisions
are immediate by default and reviewed with `--confirmation require`.
Read-only web mode can display the patch but cannot answer it. Inline terminal
buttons appear only when the entire proposed patch fits; otherwise open full detail.
If Codexometer attaches after the patch event, it attempts a bounded read of the
exact pending file-change item from Codex's `thread/items/read` endpoint. A late
first patch event can also fill the missing review. Recovery rechecks the live
request, connection and turn before enabling the existing controls; it never
reconstructs a patch from local files or revives a resolved request. Changes to
an already observed patch still invalidate the old approval. Missing, unsafe,
oversized or unsupported details remain for review in Codex.

The patch must come from the matching live thread, turn and item; Codexometer
never reconstructs approval details from files on disk. Patches are memory-only,
bounded to 64 KiB of JSON and 64 files per item. Missing, oversized, unsafe or
changed patches fail closed: review them in Codex (a fresh matching approval
request can restore controls). Directory-root grants remain in Codex because
their app-server semantics are unstable. File approvals do not offer session-wide
or persistent permission grants.

When the approval event omits the command or
directory, Codexometer associates it with the preceding command item from the
same thread, turn and item. A complete ordinary command request offers clickable
buttons matching the supported decisions Codex actually offers, with Approve Once
first when available and the remaining choices in their offered order:

- **APPROVE ONCE** grants this command immediately by default. Strict mode adds
  **CONFIRM APPROVAL**.
- **ALLOW FOR SESSION** grants session-scoped approval after **CONFIRM SESSION
  GRANT**; future prompts covered by Codex's session approval cache may run
  without asking again.
- **ALWAYS ALLOW PREFIX** applies the exact displayed persistent command-prefix
  rule after **CONFIRM PERSISTENT RULE**. Future matching commands may run
  without asking again. Each argument is quoted separately: `"git" "a b"`
  matches a different prefix from `"git" "a" "b"`.
- **DECLINE** rejects the command but lets the agent continue the turn.
- **REJECT & STOP TURN** sends Codex's `cancel` decision: reject the command and
  interrupt the turn. This is distinct from declining or closing the detail page.

Each button appears independently; a normal Accept/Cancel prompt no longer
requires a Decline option to enable approval. Unknown decision types are not
actionable. The **OFFERED DECISIONS** line shows bounded, canonical decision
names/types for troubleshooting, not conversation content. Structured
command-prefix grants are validated and their exact payload is returned; no
decision absent from the request can be submitted. For older servers omitting
the decision list, only the legacy Accept/Cancel pair is offered.

Terminal and web show tool arguments as named rows, with numbered entries for
lists. Additional permission requests show the requested access and working
directory when reported. These remain **review in Codex** requests: displaying
the scope does not enable an Approve button.

Closing the detail page cancels an unsubmitted confirmation. Each visible
approval button has a numbered shortcut (`1`–`8`, following the displayed order).
One-time approvals, decline and reject/stop act immediately by default. Broader
grants first select their confirmation. In strict mode, terminals supporting
key-release events through the [Kitty keyboard protocol](https://sw.kovidgoyal.net/kitty/keyboard-protocol/)
let **APPROVE ONCE** use the same number again after releasing it (`1`, release,
`1` for the first option). The confirmation button displays that number; held-key
repeats cannot confirm. `C` remains an alternative, whether selected by keyboard
or mouse. Terminals without key-release support retain the displayed `C`
confirmation. When a confirmation is required, session-wide and persistent grants
require `C` or clicking the confirmation button, not repeating their number. Armed confirmations expire
after five seconds and are cancelled by changing the target or leaving its view;
a new request requires a new confirmation. Strict mode also confirms decline
and reject/stop decisions. Only one session—the expanded row or full-detail
target—can display approval controls
at a time. Hidden, clipped and compact controls have no active shortcuts, and
typing in the reply editor never triggers approval shortcuts.

The following Approve Once examples describe `--confirmation require`; the
balanced default sends that choice on the first explicit action. The enhanced
confirmation shortcut depends on the **terminal application and detected keyboard
protocol**:

- **Windows Terminal 1.24 with Ubuntu/WSL:** uses `1` then `C`. Microsoft
  introduced Kitty keyboard-protocol support in
  [Windows Terminal Preview 1.25](https://github.com/microsoft/terminal/releases/tag/v1.25.622.0).
  Preview can be installed alongside Stable; open Ubuntu inside Preview to try
  the enhanced shortcut. No particular Stable rollout date is assumed here.
- **Apple's built-in Terminal.app:** uses `1` then `C`; it lacks Kitty
  keyboard-protocol support. The separate [kitty terminal app](https://sw.kovidgoyal.net/kitty/)
  supports the protocol on macOS. See also this
  [terminal compatibility guide](https://silvery.dev/guide/kitty-protocol#terminal-support).
- **Other terminals or intermediary layers:** follow the confirmation button's
  displayed shortcut. Codexometer only offers repeat-number confirmation after
  detecting event-type support and requires a key release between presses.

Kitty protocol support is **not required to run Codexometer or approve commands**.
If the confirmation button shows `C`, use `C` or click it; this is the safe
fallback in both inline and full-screen detail, not a missing approval feature.

Buttons wrap into rows when needed and sit in a pinned footer. Guarded buttons
reserve confirmation widths so other targets do not move; immediate decisions
reserve only their displayed width. The footer sits
below the scrolling request text, separated by one blank line when space allows.
Very short terminals omit that spacer first. Controls are hidden if the terminal
cannot fit them with room to read the request. When confirmation is required, it
binds exactly one choice; confirming it cannot confirm another.

Actions are bound to a single pending request on the current connection. They
become unavailable when the request is resolved or invalidated, or the connection
closes. The server arbitrates simultaneous responses from multiple clients.
Sending a decision is not proof that the command ran: check Codex for the outcome.
Failed or ambiguous sends are not automatically retried.

In full Sessions detail only, successful **Text sent ...** and **Decision sent ...**
notices use a subtle dot wave until the session context or attention state changes.
Fast activity updates retain the sent wording for at least three seconds before
switching to the live activity line; new stop or attention-needed states take priority.
After new context arrives, the wave continues with the latest available activity
while the session is observed as working with no attention flag. Recent activity alone is not enough:
the reader must observe a working shared-server thread or a live local writer
with an ongoing turn, including linked agents. It stops on completion, input/approval
or check-session flags, inactive sessions or observation errors.
Stopping the animation retains the plain successful-send acknowledgement for the
same context (or the remainder of its three-second minimum), rather than losing
delivery confirmation. New context then replaces it normally.
This is a best-effort activity indicator, not proof of execution or a progress
percentage; ordinary local observation can lag behind the session.
On the main Sessions screen, visible compact and expanded session-context boxes
also show the same activity dots at the bottom left, independently for each
session. Short boxes prioritise readable context and approval controls; the
compact view omits the dots when fewer than three body rows fit. Sent-message
acknowledgement animations remain confined to full detail.

**Live activity:** in terminal session panes and the browser (including
read-only mode), a connected shared app-server can tell you what the dots
mean. For example:

    ·●· PLAN // ■■▣□□ // STEP 3/5 // Running regression tests
    ·●· MCP // warehouse.query // Scanning 12 of 30 partitions

Only one line appears at a time. A retry or context compaction takes
precedence over tool activity, then the current plan step. The squares mark
completed, current and pending steps, **not** a percentage of time or effort.
Agent waits count the agents Codex is waiting for, not all linked agents.
Searches and image generation appear while their calls are active. Narrow
panes drop optional fields before shortening the message.

[MCP progress](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/app-server/README.md#mcp-task-progress)
requires Codex 0.180.0+ and a tool that reports it. The latest message replaces
the previous one in place. If calls overlap, the most recently updated active
call is shown; finishing it reveals any other active call. Tool text such as
“Waiting for input” is informational. Only a real request enables an action.
These messages are not part of the reply, Copy payload or saved history. With
no live detail the terminal falls back to its usual dots.

Full approval reviews use a separate **65,536-character** budget, so longer commands and justifications retain their complete text and decision buttons. Ordinary telemetry excerpts remain limited to 4,096 characters. Requests exceeding the approval budget still require Codex; the reason stays pinned below the scrolling Detail text. **Home/End** jump to the first/last Detail line. Approval controls stay fixed while the review scrolls. Tabs, leading/trailing whitespace and Windows line endings do not disable approval buttons; display formatting preserves the original command and directory used for the decision.

Local rollout logs do **not** persist Codex's approval-request events, so a local
preview can show only the message preceding an approval. `INPUT NEEDED` or
`CHECK SESSION` alone never enables these controls. Requests with missing,
truncated or sanitised-away details, unsupported network requests, incomplete file changes, permission
grants and other unsupported requests remain **REPLY IN CODEX**. The complete
eligible request is available in the scrollable detail, not just the compact
two-line preview. Unsupported requests may have only a bounded excerpt.

When controls are unavailable, the detail page explains why beside
**REPLY IN CODEX**: for example, missing command/directory or request identity,
additional permissions, unsupported network details, unavailable complete file changes, no supported decisions,
truncated or sanitised text, local-only observation, or a resolved/disconnected
request. Eligible requests on small terminals instead explain that the terminal
must be enlarged. These diagnostics do not relax any approval safeguards.

The readout's **C(Y)CLE** button or `y` synchronizes the listed rows at their
most detailed current layout, then cycles graph-only, split and wide layouts
(shortened to `[Y]` in narrow layouts). The global choice survives restarts. No excerpt is saved to disk by Codexometer. Recent-turn browsing
uses a bounded in-memory cache and read-only app-server history where available.
Each retained excerpt is capped at 4,096
Unicode characters; startup reads only a bounded 256 KiB rollout tail, so older
context can be unavailable. Terminal escapes and control/bidirectional-formatting
characters are stripped. Previews remain in their original language and are not
LLM-generated summaries. `--demo` includes example context and a simulated
command approval choices without accessing a real conversation or executing
any command; restart the demo to reset its approval.

### Saved presentation preferences

Codexometer's presentation preferences store only the selected theme, main tab,
Quota view, benchmark filter, benchmark ranking weight, and the global Sessions
detail level. No benchmark result, message content, credential, session
ID, email, or account ID is written to that file. The small JSON file uses the
platform-standard user configuration directory:

- Linux: `$XDG_CONFIG_HOME/codexometer/preferences.json`, normally
  `~/.config/codexometer/preferences.json`;
- macOS: `~/Library/Application Support/codexometer/preferences.json`;
- Windows: `%AppData%\codexometer\preferences.json`.

Missing, unreadable, or malformed preferences never prevent startup;
Codexometer falls back to its safe defaults. Restarting returns to your last main
tab and remembers your Quota view separately. First launch defaults to Quota →
Bars; older preferences without a main tab reopen the saved Quota view.
Restoring a tab does not resume a benchmark run or reopen an approval dialog.

### Usage data lifetime

Usage history and reports are held in memory only, in both terminal and web
mode. Codexometer does not create, read or update `usage-history.json`, record
quota observations on disk, or reconstruct account history from local rollouts.
Any file left by an earlier development build is ignored and is not automatically
deleted. Saved presentation preferences are unaffected. API-EQ learning also
remains process-local and starts afresh after a restart.

### Benchmark authentication and usage boundary

> [!IMPORTANT]
> Codexometer's benchmarks are intended for a person running the local client
> with their own Codex authentication and quota. They are not a way to convert
> a ChatGPT subscription into general API traffic, re-serve model access, or
> share one person's included usage with other users. Do not deploy a shared
> benchmark service backed by one person's subscription. You remain responsible
> for complying with the terms and policies of OpenAI and each external
> benchmark provider; this project cannot guarantee that guidance or enforcement
> will remain unchanged. If you choose to run a benchmark with **Sign in with
> ChatGPT** subscription authentication, you do so at your own risk.

The justification for supporting the prevailing Codex login is that OpenAI's
[authentication documentation](https://learn.chatgpt.com/docs/auth) expressly
distinguishes **Sign in with ChatGPT** for subscription access from API-key
authentication for usage-based access. OpenAI also documents
[Codex app-server](https://learn.chatgpt.com/docs/app-server) as the interface
for embedding Codex into another product, including its ChatGPT login flows. A
[public clarification from OpenAI's Codex and ChatGPT lead](https://x.com/thsottiaux/status/2090675027670978569)
further says that using included subscription usage through **Sign in with
ChatGPT** is fine in official or OSS clients; it identifies converting a
subscription into API traffic for re-serving or sharing across users as the
unsupported pattern. That post is useful operational guidance, not a
contractual guarantee.

Codexometer stays on the client side of that boundary: it invokes the official
local Codex app-server for the authenticated user, runs bounded user-triggered
trials, and reports results locally. It does not expose an inference API,
forward ChatGPT credentials, or offer another user access to the account. For
unattended automation, CI, or a centrally hosted benchmark service, use an
appropriately owned API-key-authenticated setup instead; OpenAI recommends API
key authentication for programmatic Codex CLI workflows and the
[Codex SDK](https://learn.chatgpt.com/docs/codex-sdk) for automated jobs and CI.
The separate DigBench token described below authorizes only DigBench and does
not change how Codex itself is authenticated.

For a clearer billing boundary, supply your own OpenAI API key. A dedicated key
takes precedence over the prevailing ChatGPT login for **all** benchmark model
discovery and runs, including DigBench:

```sh
export CODEXOMETER_BENCHMARK_API_KEY="<openai-api-key>"
codexometer
```

`OPENAI_API_KEY` is accepted as a fallback when the dedicated variable is not
set. Codexometer removes both variables from its normal child environment and
passes the selected value only in the documented `account/login/start` request
to a benchmark-only app-server. That server uses a temporary `CODEX_HOME` and
ephemeral in-memory credential storage, so it neither replaces the normal Codex
login nor persists the key. API-authenticated trials use standard usage-based
API billing; quota monitoring continues to use the prevailing Codex login.
Environment variables may still be visible to other processes running as the
same operating-system user, so supply secrets only on a trusted local machine.
Neither key is written to preferences or accepted as a command-line argument.

### Experimental DigBench agentic run

Codexometer includes an experimental integration for
[DigBench](https://digbench.ai/), an external benchmark of discovering unknown
rules in interactive text games. Supplying `DIGBENCH_API_TOKEN` adds
**DIGBENCH** to the Benchmark tab's **Suite** selector alongside the always
available **CODEXOMETER CORE** and **CODEXOMETER EXTENDED** suites. At launch,
Codexometer calls
authenticated `GET /games` and uses every game name returned by DigBench; no
`P-x` catalog is compiled into Codexometer. Select the DigBench suite, open
**Scope**, and use its game, model, and reasoning-level checkboxes to check all,
clear all, or choose any subset. **Run Scope** executes every selected game
against every selected compatible model/reasoning-effort pair. **Run All**
executes every discovered game against every compatible pair. Both controls
display the exact remote-session count and require a second confirmation by
default before creating those sessions, because every game/pair invocation creates a persisted
remote session with a random seed.

Create a token from the [DigBench token page](https://digbench.ai/account/tokens)
(sign-in is a passwordless email link) and place it in the environment:

```sh
export DIGBENCH_API_TOKEN="<token>"
codexometer
```

For a headless exploratory run, the default is `gpt-6.2-sol` with `high`
reasoning effort:

```sh
codexometer --digbench-game P-1
```

The published Codex condition is still `gpt-5.6-sol` with `high`. Run it
explicitly if that pair is available in your catalog:

```sh
codexometer --digbench-game P-1 --digbench-model gpt-5.6-sol --digbench-effort high
```

DigBench Scope labels that exact model and effort as the published condition.
For another exploratory run, or if the default is unavailable, pick an
available pair from **Scope** and pass it with `--digbench-model` and
`--digbench-effort`. Codexometer does not switch models automatically.
`xhigh` is an enhanced Codexometer experiment, not a paper condition.
Runs time out after two hours by default; use `--digbench-timeout` to change it.

The command creates a fresh remote DigBench session, so invoking it is an
external write as well as a model run that consumes either Codex subscription
quota or usage-billed API tokens, according to the authentication choice above.
DigBench persists sessions and currently exposes no deletion endpoint. The
token is read only
from `DIGBENCH_API_TOKEN`, is never written to Codexometer preferences, and is
removed from the process environment before Codex is spawned. It is used only
by Codexometer's native HTTPS client to start the session. Codex sees only
session-scoped `get_session` and `step` tools, not the account token.

The game runs in one ephemeral Codex app-server thread with a writable temporary
workspace and no approval prompts. The model may use its normal local tools for
notes, matching DigBench's agentic-harness design, but its only game access is
the scoped dynamic-tool bridge. Step calls are safely retried using DigBench's
idempotent `step_index` protocol; session creation is never automatically
retried because that endpoint does not document idempotency.

The model-facing instructions retain Codexometer's session-isolation and useful
scratch-note guidance while following the agentic prompt published in the
[DigBench paper](https://arxiv.org/abs/2608.12593). Codex receives the API's task
description, including any objective or special-action guidance that does not
reveal the rules, plus `creative_toggle` when the state supplies it. Every move
is explicitly an observe → reason → one-action cycle: Codex is told to wait for
and inspect the authoritative result before choosing another move, including
when deliberately testing a sequence. Tool results sent back into the model are
compact game-state slices so repeated session metadata and schemas do not crowd
out useful history. This compaction does not discard game observations, legal
actions, limits, transitions, progress, or creative-mode state. The derived
`levels_beaten` score stays in the operator-facing transcript and UI rather than
being supplied to the model.

In the TUI, each selected game run appears immediately in the existing result
table and can be opened while it is in progress. Its benchmark-only detail view
shows every Codexometer-authored developer instruction, the complete game prompt
with the session ID redacted, and the dynamic-tool definitions. It then presents
each game exchange as a sanitized **Tool Request** and full **Tool Response**,
followed by the concise **Move** and authoritative **State** representation, so
the solving workflow remains readable without losing protocol detail. The full
recorded response intentionally remains richer than the compact state returned
to the model. The final
model response completes the visible
`Policy → Prompt → Tools → Tool Request → Tool Response → Move → State → Final Response`
workflow. The **Copy** control exports that complete captured view. DigBench
session IDs, credentials, request headers,
temporary paths, local scratch-work commands, internal app-server context, Codex
platform instructions, and Codex reasoning are never included. **Stop** requests
interruption of the active Codex turn, retains the captured transcript, and marks
the row stopped.

The headless command prints the selected game, model, effort, and billing source
before connecting. It then reports remote-session creation, Codex-turn startup,
authoritative level/step/status updates after successful game-tool calls, and a
content-free elapsed-time heartbeat every 15 seconds while Codex is working.

The final line reports `WIN`, `LOSS`, or `INCOMPLETE`, levels beaten, total game
steps, duration, tokens, and estimated standard API-equivalent cost. A win
requires the authoritative terminal combination `done: true` and
`state.status: "completed"`; `game_over` is a loss. Contradictory terminal
fields fail as a protocol error. DigBench assigns a random game seed and does
not currently accept a requested seed. Codexometer still assigns an
**observed-run rank** to completed DigBench rows, calculated independently from
Core and Extended results with the same correctness-first cost/time formula
described below. A win counts as a pass; a loss or incomplete attempt counts as
a failure; stopped rows remain unranked. Levels beaten, steps, and token counts
remain visible diagnostics but do not affect the rank.

This rank compares the attempts Codexometer actually observed; it is not a
controlled or definitive model ranking. Different model/effort combinations
may receive game instances whose difficulty varies with their server-assigned
seed, and the API cannot currently pair combinations on the same seed. Treat a
single run as exploratory, and use repeated runs with aggregate outcomes when
drawing broader conclusions. Rankings shown while a suite is running are also
provisional because combinations may temporarily have different numbers of
completed games.

### Deterministic benchmark

![Benchmark result matrix in Rust, with ranking modes, pass and fail outcomes, elapsed time, tokens and API-equivalent cost](assets/screenshots/benchmark.png)

_Illustrative results only: these numbers are synthetic, not measured model performance or price comparisons._

The Benchmark tab groups its built-in deterministic challenges into two
always-available suites: **CODEXOMETER CORE** contains the original Easy and
Moderate set, while **CODEXOMETER EXTENDED** contains the later Hard set. The
**Suite** arrows therefore always switch between at least two choices. A third
**DIGBENCH** choice appears when its credentials and launch-time catalog are
available. The selector reserves a stable responsive track for the longest
suite name, so its controls do not move as the selection changes.

Codexometer discovers models visible to the active benchmark authentication and
their supported reasoning efforts through `model/list`. Initially every
benchmark in each built-in suite and every compatible model/effort pair is
selected. Press `s` or click **Scope** to open a separate selection screen:
every benchmark in the active suite, model, and reasoning level has its own
checkbox, and each group has a **Check All** control that changes to **Clear
All** when the whole group is selected. Core and Extended retain independent
benchmark selections when you switch between them.

The supported reasoning levels shown beside each model dim immediately when
they fall outside the selected scope. Scroll inside the box with the mouse
wheel or Page Up/Down. Click a checkbox, or select it with Up/Down and toggle
it with Space/Enter. Click **Done** or press `d` to save; `Esc` cancels the
edits. Unsupported model/effort intersections are never counted or run.

Press `b` or click **Run Scope** to execute each selected benchmark against
every selected compatible model/effort pair. The button is enabled whenever
that scope contains at least one benchmark and one compatible pair, and its
label shows the resulting turn count. **Run All** deliberately ignores the
scope and executes every benchmark in the active suite against every compatible
model/effort pair. Codexometer displays that exact total and, by default, requires
a second confirmation within five seconds. `--confirmation none` skips that
extra step; strict mode also confirms individual built-in scope launches. A fresh, ephemeral, read-only app-server
thread is used for each built-in trial, so benchmark history does not clutter
normal Codex sessions. The turns still consume the same account quota shown by
Codexometer unless a benchmark API key is supplied; with a key, they use
standard usage-based API billing instead.

Each model/effort trial has a five-minute deadline. If an in-flight turn reaches
that deadline, Codexometer requests `turn/interrupt`, waits for the matching
`turn/completed` event, records that combination as `FAIL`, and continues with
the remaining combinations. App-server transport failure or failure to confirm
timeout interruption still stops the suite because the server's state is then
unsafe or unknown.

The **Stop** control remains visible but disabled until a suite starts. Press
`x` or click **Stop** to request `turn/interrupt` for the current trial and wait
for its matching completion before the temporary app-server is closed.
Completed results are retained, the current row becomes `STOPPED`, remaining
trials are not started, and the status reports how many planned trials were
complete. A stopped row is incomplete rather than failed, so it appears under
**All** but not the **Fail** filter or rankings. If remote interruption cannot
be confirmed before cleanup, the stopped result reports that uncertainty as a
**Stop Issue**.

The current trial appears in the existing Result Matrix immediately as an
`IN PROGRESS` row, before any result has completed. Click that or any completed
row, or use `Up`/`Down` followed by `Enter`, to replace the matrix with the
run's scrollable detail. An open live detail updates as safe benchmark events
arrive, then changes in place to the final `PASS`, `FAIL`, or `STOPPED` result. It shows the
requested and actual model, effort, task, outcome, live duration, token classes,
API-equivalent cost, exact benchmark prompt, visible structured response
(including the submitted Starlark), policy events, and deterministic-verifier
result. In the matrix, press `c` or click **Copy** at the lower right to export
a clean Markdown table containing only the eight column headings and every data
row. The export includes filtered and off-screen rows, retains the current sort
and rank weighting, and excludes the Show and Rank controls.

`Esc` returns to the same selected matrix row. Page keys, arrow keys, and the
mouse wheel scroll a long detail. With a detail open, press `c` or click
**Copy** at the lower right to copy the complete unstyled detail, including
interactions below the visible scroll window. Both copy actions use the
terminal's OSC 52 clipboard support, which is not available in every terminal.

This transcript is deliberately benchmark-only. It is populated directly by
the ephemeral thread that Codexometer created for that trial, bounded to 4,096
entries of at most 64 KiB each and 1 MiB total, retained only in process
memory, and discarded when a new suite starts or Codexometer exits. It does not
subscribe to or read ordinary Codex conversations, and it excludes reasoning
events, credentials, request headers, and internal app-server IDs.
Codexometer sends result data or that bounded transcript to the system clipboard
only when you explicitly press `c` or click **Copy**; the clipboard then falls
under your operating system and terminal's normal retention behavior.

#### Challenges and difficulty

Every trial asks the model to return one named Starlark function:

| Suite | Challenge | Difficulty | Required behavior | Verification set |
| --- | --- | --- | --- | --- |
| Core | **Merge Ranges** | Easy | Sort inclusive integer ranges and merge every overlapping or adjacent pair into a canonical union. It must handle empty input, duplicates, nesting, negatives, and arbitrary order. | 8 hand-written edge cases + 48 reproducibly generated cases |
| Core | **LRU Cache** | Moderate | Process integer `put` and `get` operations, update recency, evict the least-recently-used entry, and return both get results and final entries in most-recently-used order. Capacity zero is valid. | 5 hand-written edge cases + 40 reproducibly generated cases |
| Core | **Expression** | Moderate | Evaluate tokenized non-negative integers with `+`, `-`, `*`, parentheses, normal precedence, and left associativity—without `eval`. | 8 hand-written edge cases + 40 reproducibly generated expressions |
| Core | **Shortest Path** | Moderate | Return the minimum four-direction move count through a rectangular blocked/open grid, or `-1` when no route exists. | 5 hand-written edge cases + 40 reproducibly generated mazes |
| Extended | **Dependency Scheduler** | Hard | Find the minimum makespan for a small dependency DAG with job durations and a limited number of identical workers. Correct solutions must reason about precedence, concurrency, and cases where immediately starting every available job is not optimal. | 6 hand-written edge cases + 8 reproducibly generated DAGs |
| Extended | **Version Resolver** | Hard | Select one version per package while satisfying inclusive dependency ranges and exact conflicts, then return the lexicographically greatest valid solution. | 5 hand-written edge cases + 12 reproducibly generated catalogs |
| Extended | **Event Processor** | Hard | Reorder ledger events by sequence and apply idempotency, transfers, freezes, reversals, failure precedence, and a canonical audit result. | 5 hand-written edge cases + 10 reproducibly generated event streams |

The difficulty labels are documentation rather than part of the terminal names.
Hard challenges deliberately combine more rules or require bounded search, which
should create more separation between models and reasoning efforts than simply
making the easier inputs larger.

#### Ranking

The `RANK` column is an overall ranking for each model/reasoning-effort
combination across every completed row currently in the result matrix. It uses
ordinal cost and time positions—not raw dollars and seconds—so the distance
between first and second place on either axis is always one rank position,
regardless of the difference in the underlying measurements.

Rankings are isolated by benchmark provider: deterministic Core/Extended
results and randomized DigBench results are never combined. For DigBench,
`PASS` and `FAIL` in the algorithm below mean `WIN` and `LOSS`/`INCOMPLETE`, and
the seed disclaimer in the DigBench section applies.

The algorithm is:

1. Group completed rows by requested model ID and reasoning effort. A reported
   model reroute remains part of the requested combination that produced it.
2. For each combination, count passes and failures, sum non-negative wall time,
   and sum API-equivalent cost. Cost is complete only when every row in that
   combination has a finite, non-negative cost measurement.
3. Partition combinations into correctness tiers with identical pass and
   failure counts. Within each tier, rank combinations independently by
   ascending total cost and ascending total wall time. Equal measurements share
   a competition rank: for example, `1, 2, 2, 4`. Every incomplete-cost
   combination ties on the cost axis after every cost-complete peer in its tier.
4. Calculate a lower-is-better weighted score from cost rank `C` and time rank
   `T` according to the selected mode:

   | Mode | Formula | Equivalent weighting |
   | --- | --- | ---: |
   | **Cost** | `3C + T` | 75% cost / 25% time |
   | **Balanced** | `C + T` | 50% cost / 50% time |
   | **Speed** | `C + 3T` | 25% cost / 75% time |

5. Produce the final order lexicographically: more passes first, then fewer
   failures, then lower weighted score. Correctness therefore always dominates
   efficiency; a cheap, fast failure cannot outrank a combination with more
   passes. Combinations equal on all three comparisons share a competition rank.

Click **Cost**, **Bal**, or **Speed** in the Result Matrix control row, or press
`w` to cycle them. The ranking is recomputed immediately without rerunning any
trial. Token counts remain visible diagnostics but do not affect rank. The same
overall rank is repeated on each task row for that combination, and the rank
heading is clickable like the other sortable headings.

Missing cost is penalized on the cost axis, but it does not automatically force
the combination to the bottom of the final table. A sufficiently strong time
rank can still compensate in Balanced or Speed mode. If every combination lacks
cost, they all tie on the cost axis and the final efficiency order is determined
by time in every mode. If only part of a combination's cost ledger is missing,
its known costs are not used to infer a partial position: the whole combination
is treated as cost-incomplete.

Rankings update as results arrive, so they are provisional until a run finishes.
Cost and time axes are recalculated among peers in the same current correctness
tier. During a task-major Run All execution, one combination can temporarily
have one more completed row than the others, so an in-progress rank should not
be compared with the final result.
They inherit the API-equivalent caveats below; in particular, unknown prices
sort behind complete measurements on the cost axis and prompt-cache order can
affect that axis. Correctness remains the dominant criterion.

#### How PASS and FAIL are decided

There is no LLM judge and no subjective scoring. Codexometer loads the returned
function into its embedded Starlark interpreter, runs every case for that
challenge, computes the expected result with a separate Go reference
implementation, and compares the values exactly. It also snapshots the input
and rejects a solution that mutates it.

A row is `PASS` only when all of the following are true:

- the turn completes and returns the required strict JSON object containing
  Starlark source;
- the source loads, defines the correctly named callable, and stays within the
  64 KiB source limit and the difficulty-appropriate per-case execution budget:
  250,000 steps for Easy/Moderate challenges or 2,000,000 steps for Hard challenges;
- every hand-written and generated case returns the exact reference answer with
  the required type and bounded shape; and
- the turn does not emit a tool-use item; and
- none of the supplied inputs are mutated.

Any syntax/runtime error, timeout, malformed response, wrong type or value,
mutation, safety/size-limit violation, or failed case produces `FAIL`. The first
failure is retained as the row's diagnostic. The test data is deterministic, so
the same Codexometer version judges every model/effort combination identically.

Starlark is a deliberately small, Python-like embedded language. Every prompt
includes the same compact language contract—available statements and built-ins,
plus the absence of `while`, recursion, imports, `load`, and `eval`—to reduce
advantage from prior syntax familiarity. It cannot remove that advantage
entirely: these results measure algorithmic coding through Starlark and may
favor models stronger at Python-like languages. They are not a language-neutral
measure of general model quality.

Codexometer links the Starlark interpreter into the standalone binary and
exposes no filesystem, process, network, clock, or environment capabilities to
submitted code. Restricted return types and bounded result sizes add further
containment.

#### Interpreting token and API-equivalent figures

Codexometer asks the local app-server for its opt-in `rawResponse/completed`
telemetry and, when a complete valid ledger is available, sums the exact usage
reported for each upstream response in the turn. Because that event is an
internal experimental Codex interface, older app-servers may reject or omit it;
Codexometer then falls back automatically to the final cumulative
`thread/tokenUsage/updated` value for the fresh one-turn thread. Both event types
are matched to the expected thread and turn IDs so activity from another trial
or Codex session is not included.

Before displaying either source, Codexometer checks that all token fields are
non-negative, cached plus cache-write input does not exceed total input,
reasoning output does not exceed output, total equals input plus output, and
cumulative updates never regress. When both complete raw-response and cumulative
telemetry are present, their totals must agree. A valid cumulative total can
stand in for an omitted raw usage payload; otherwise missing, duplicate, or
inconsistent telemetry displays `N/A`. It is never silently converted to zero
or clamped into a plausible value, and the status panel retains the reason.

The displayed total includes all reported input tokens—including cached input
and cache-write input—and all reported output tokens. Reasoning tokens are
already included in the output-token total and are not added a second time.

`API EQ` is an estimated **standard text-token API equivalent**,
not a bill, a ChatGPT subscription charge, or a prediction of how much account
quota the turn consumed. Codexometer separates ordinary input, cached input,
cache-write input, and output, then applies the per-million-token prices known
to this Codexometer release. Usage availability and price availability are
tracked separately: a valid token total can still have `API EQ` shown as `N/A`
for an unknown model or a token class whose price was not published when the
release was built. Codexometer does not inherit or guess such a price. Pricing
can change after a binary is released; consult the
[official OpenAI API pricing page](https://developers.openai.com/api/docs/pricing)
for current values. The compiled table was last updated from
that page on **2026-12-12**; every pricing-bearing Quota or Benchmark footer
displays both the retrieval date and a terminal hyperlink to the source when
space permits, so stale embedded pricing is visible while interpreting results.
The maintained table uses these standard USD rates per million tokens. All
entries were checked against the official pricing page on the date above.

| Model | Input | Cached input | Cache writes (30 minutes) | Output |
| --- | ---: | ---: | ---: | ---: |
| [GPT-6.3 Astra](https://developers.openai.com/api/docs/models/gpt-6.3-astra) | $8.00 | $0.40 | $10.00 | $40.00 |
| [GPT-6.2 Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra) | $8.00 | $0.40 | $10.00 | $40.00 |
| [GPT-6.2 Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol) | $2.00 | $0.10 | $2.50 | $10.00 |
| GPT-6 Astra | $10.00 | $1.00 | $12.50 | $50.00 |
| [GPT-6.1 Sol](https://developers.openai.com/api/docs/models/gpt-6.1-sol) | $2.00 | $0.10 | $2.50 | $10.00 |
| [GPT-6.1 Terra](https://developers.openai.com/api/docs/models/gpt-6.1-terra) | $1.00 | $0.05 | $1.25 | $5.00 |
| [GPT-6 Sol](https://developers.openai.com/api/docs/models/gpt-6-sol) | $2.00 | $0.20 | $2.50 | $10.00 |
| [GPT-6 Luna](https://developers.openai.com/api/docs/models/gpt-6-luna) | $0.10 | $0.01 | $0.125 | $0.50 |
| [GPT-5.6 Sol](https://developers.openai.com/api/docs/models/gpt-5.6-sol) | $5.00 | $0.50 | $6.25 | $30.00 |
| GPT-5.6 Terra | $2.00 | $0.20 | $2.50 | $12.00 |
| GPT-5.6 Luna | $0.20 | $0.02 | $0.25 | $1.20 |
| GPT-5.5 | $5.00 | $0.50 | Not published | $30.00 |
| GPT-5.4 | $2.50 | $0.25 | Not published | $15.00 |
| GPT-5.4 Mini | $0.75 | $0.075 | Not published | $4.50 |
| GPT-5.3 Codex | $1.75 | $0.175 | Not published | $14.00 |
| GPT-5.2 | $1.75 | $0.175 | Not published | $14.00 |

For GPT-6.3 Astra, GPT-6.2, GPT-6.1, GPT-6, GPT-5.6, GPT-5.5 and GPT-5.4 (not Mini), above 272,000
input tokens per response, input and cache rates double and output rates
multiply by 1.5 for the entire response. Models without maintained long-context
rates remain unpriced above that threshold. Requested Fast/priority pricing
doubles the applicable rates in live estimates, except GPT-5.5's 2.5× rate;
long-context Fast pricing for GPT-5.4 and GPT-5.5 remains unpriced. Maintained
Flex rates are half Standard for GPT-6, GPT-6.1, GPT-5.6, GPT-5.2 and GPT-5.5.
GPT-6.3 Astra and the GPT-6.2 models don't support Flex; their Batch rates are
not substitutes. GPT-6.3 Astra doesn't support Ultrafast. Ultrafast is 6×
Standard for GPT-6 Astra and GPT-6.1 Sol. For GPT-6.2 Astra and Sol, it is
3× through 28 February 2027, then 6× from 1 March 2027 (Pacific time).
Codexometer uses each response's timestamp for this promotion; GPT-6.2
Ultrafast responses without a timestamp remain unpriced. GPT-6.1 Terra has no
maintained Ultrafast price, and the unpublished ID `gpt-6-terra` is not treated
as an alias. Benchmark API EQ
continues to use standard pricing.

Cache-write estimates use the published 30-minute rates. The observed token
breakdown does not identify retention duration; 12-hour cache writes cost more
and are not separately accounted for. API EQ uses the embedded price snapshot,
so older usage observed in local logs may be valued at a newer rate. This
includes GPT-5.6 Sol, whose previous promotional rates are no longer in the
current OpenAI pricing table.
The estimate does not apply Batch rates or discounted background completion
windows.

The figures are useful for comparing these particular observed trials, but
they have important limitations:

- They do not reveal the private quota-weighting rules used by ChatGPT plans,
  and should not be converted into quota percentages or treated as dollars
  actually charged.
- Prompt-cache state can depend on earlier activity and benchmark order. A
  later trial may receive cheaper cached input or incur a cache write that an
  otherwise identical trial would not, so observed API-equivalent cost is not
  a cache-neutral ranking.
- When exact per-response usage is present, long-context price thresholds are
  applied to each response independently. A cumulative-only turn beyond the
  threshold displays `N/A`, because its response boundaries cannot be proven.
  The raw event still does not associate a distinct model with each response.
- If Codex reroutes a turn, usage is priced using the final reported model. A
  turn that actually spans differently priced models cannot be reconstructed
  exactly without a response-to-model association.
- Tool use is prohibited for these hermetic trials. If a tool-use item is
  observed, the row is forced to `FAIL` and `API EQ` is `N/A`, even when valid
  text-token telemetry was also reported.
- Exact raw-response telemetry is an internal experimental app-server facility
  and may change independently of Codexometer. The validated cumulative path is
  retained for compatibility, but it does not preserve a response-by-response
  ledger.
- Model-specific Codex instructions and tool descriptions are part of reported
  input usage. That is appropriate when comparing the real Codex experience,
  but it is not a measurement of the challenge prompt in isolation.

PASS/FAIL evaluation is independent of these measurements: incomplete or
ambiguous token telemetry does not make an incorrect program pass, and a valid
program can still have an unavailable or approximate cost.

#### Measurement hardening status and guidance

The measurement path is deliberately fail-closed. Its current hardening status
is:

| Priority | Safeguard | Status |
| --- | --- | --- |
| **P0** | Distinguish missing telemetry from a genuine observed zero | Complete |
| **P0** | Reject negative, inconsistent, regressing, or overflowing token data | Complete |
| **P0** | Track token availability independently from price availability and retain the reason for `N/A` | Complete |
| **P1** | Prefer a validated per-response ledger, with a validated cumulative compatibility fallback | Complete |
| **P1** | Detect prohibited tool-use items, force the trial to `FAIL`, and invalidate `API EQ` | Complete |
| **P1** | Apply the correct pricing tier to long-context responses | Complete for exact per-response telemetry; ambiguous cumulative-only long contexts fail closed |
| **P2** | Reduce cache-order bias with balanced warm-ups, randomized ordering, or repeated trials | Open |
| **P2** | Report a cache-neutral comparison alongside the observed cached cost | Open |
| **P2** | Price mixed-model reroutes from a response-to-model association | Open; the current raw event does not expose that association |
| **P2** | Record pricing-table provenance and make stale compiled pricing conspicuous | Complete; every pricing-bearing Quota or Benchmark footer shows its source and retrieval date when space permits |
| **P2** | Add explicit compatibility diagnostics for future experimental-event schema changes | Complete for usage objects; unknown token fields fail closed and older servers retain the cumulative fallback |

Future accounting changes should preserve these rules:

- Never treat absent or invalid telemetry as zero, and never clamp malformed
  fields into a plausible value.
- Validate individual responses, overflow-safe aggregates, cumulative
  monotonicity, and raw-versus-cumulative agreement before setting usage as
  available.
- Keep correctness, usage availability, and cost availability as independent
  states. An unavailable price must not erase a valid token count, and a
  measurement problem must not change the deterministic Starlark verdict.
- Prefer exact response telemetry only when response IDs are present and unique;
  retain the cumulative path for compatible older app-servers.
- Do not infer prices for unknown models or unpublished token classes. Unknown
  usage fields must make costing unavailable. Update the compiled table only
  from published OpenAI pricing, and update its source retrieval date at the
  same time.
- Treat any tool-use item as a benchmark protocol violation. Text-token pricing
  alone cannot represent separately priced or externally executed work.
- Cover missing fields, invalid invariants, integer overflow, duplicate events,
  event regression, source disagreement, tool use, and experimental-protocol
  fallback in tests. Keep race-enabled CI green on Linux, macOS, and Windows.

Correct mixed-model reroute costing will require each upstream response to be
associated with the model that actually served it. Cache-neutral or
repeated-trial reporting would improve comparison quality without changing the
deterministic PASS/FAIL verifier.

## Options

The full-screen terminal UI and browser interface randomly choose one of three
CODEXOMETER entrances:

- The logo slides in from the right.
- A dot blinks three times, then advances as the name is typed letter by letter.
- Eleven random characters shuffle and resolve into the name in a random order.

All three use the same full-width block lettering at the vertical centre, then
shrink into the header before the dashboard appears. Data loads during the
roughly two-to-three-second animation. Press any key or left-click to skip.
The browser plays it once per page load, respects reduced-motion preferences,
and uses the same block logo in its header. In the terminal, `q` or Ctrl+C quits
immediately; inline mode and terminals smaller than 68 columns or eight rows
open directly.

```text
update [--check]   upgrade this copy or check for a newer stable release
--codex PATH       path to the Codex CLI (default: codex)
--check-auth       verify the current Codex login and exit
--error-log PATH   opt into bounded JSON operational diagnostics (off by default)
--verbose          add diagnostic context to --error-log; never raw payloads
--confirmation MODE  balanced (default), none, or require; see Confirmation policy
--demo             preview simulated quota, Sessions, Usage, and benchmark data
--inline           render inline instead of using the alternate screen
--web              experimental read-only browser interface (loopback only)
--web-control      opt into browser session approvals/prompts (requires --web)
--web-port PORT    local browser port (default: 0/automatic; requires --web)
--refresh DURATION refresh interval (default: 1m)
--quota-step-down PERCENT:MODEL:EFFORT[:SPEED[:ask|auto]] set a session profile at a quota threshold (repeatable; default ask)
--reset-threshold PERCENT show available resets at this consumption level (0-100; default: 80)
--reset-warning-hours HOURS expiry warning lead time (default: 72; 0 disables)
-v, --version      print the version and exit
```

Examples:

```sh
# Refresh every 30 seconds
codexometer --refresh 30s

# Keep output in terminal scrollback rather than using a full-screen buffer
codexometer --inline

# Use a separately installed Codex build
codexometer --codex ~/bin/codex

# Ask before lowering model, reasoning and speed as weekly quota is consumed
codexometer \
  --quota-step-down 80:gpt-5.6-sol:medium:standard \
  --quota-step-down 95:gpt-5.6-luna:medium:slow
```

### Quota step-down profiles

`--quota-step-down PERCENT:MODEL:EFFORT[:SPEED[:ask|auto]]` configures an opt-in profile
for the longest ordinary Codex quota window (normally the weekly window). The
flag is repeatable and thresholds must be unique. `SPEED` is optional and may
be `fast`, `standard`, `slow`, `priority` or `flex`. Names such as `fast` and
`slow` are resolved against the model's advertised service tiers; `slow` is
**not** assumed to mean Flex. Unsupported models, reasoning levels and speeds
are rejected before changing settings. `standard` clears an explicit tier;
omitting speed leaves the session's current tier intact.
Codexometer ships no enabled profile and does not infer which model is cheaper.

When one or more steps are configured, Codexometer adds a **Thresholds** view
after **Resets** within **Quota**, in both the terminal and experimental web interface. It keeps
the complete policy visible in trigger order, including model, reasoning level,
speed and `ask`/`auto` behavior, and marks the active and next steps against the
longest Codex quota window. The tab is omitted entirely on ordinary launches;
saved Thresholds navigation falls back to Bars when no policy is
configured. Approvals remain attached to their individual sessions in
**Sessions** rather than being actioned from the policy overview.
`ACTIVE` identifies the selected policy, not confirmation that every session has
applied it; `PASSED` means a higher threshold now takes precedence. Scroll long
policies with the mouse wheel, arrow keys or Page Up/Down in the terminal.

The optional final mode defaults to **`ask`**, preserving per-session approval
for existing command lines. **`auto`** authorizes applying the profile at launch:
when the threshold is reached, each eligible loaded session is updated for its
subsequent turns without a quota approval pill. A running turn is not interrupted.
For example, mix automatic and reviewed thresholds:

```sh
codexometer \
  --quota-step-down 80:gpt-5.6-sol:medium:standard:auto \
  --quota-step-down 95:gpt-5.6-luna:low::ask
```

An empty speed field (`::auto` or `::ask`) preserves the current speed. Automatic
updates are attempted once per session at the active threshold, with fresh quota
and session checks. New sessions follow the same policy. Already-matching
sessions are considered handled; subsequent manual changes are left alone.
Rejected or unverified updates remain visible in session detail and are not
automatically retried. A later threshold can apply its own profile. Tracking is
in memory and resets when Codexometer restarts or the quota window changes;
restarting with `auto` grants fresh consent to apply the active policy.

An unreadable session does not block other successfully checked sessions. Failed
or uncertain browser outcomes remain visible during transient read failures,
without exposing raw upstream error details. A definite rejection is distinguished
from a lost acknowledgement, whose outcome remains unknown; neither is retried.

In `ask` mode, at a reached threshold, eligible sessions in the terminal **Sessions** tab get a
**QUOTA THRESHOLD** attention pill. Click it to review that session's current and
proposed model, reasoning and speed in its detail pane. Controls also appear in
split/wide detail when the entire review fits; otherwise open full detail or
enlarge the terminal. The Quota page retains only its existing reset controls.

Click **APPLY PROFILE** (or press `1` for the selected session), then click
**CONFIRM PROFILE** or press `C` within ten seconds. Click **SKIP** or press `2`
to skip that session at the current threshold; `Esc` cancels confirmation.
Applying a profile is immediate with `--confirmation none`. Strict mode also
reviews Skip, using `C` or a confirmation click to commit and `Esc` to cancel.
Navigation, resizing and inventory refresh disarm confirmations. Each approval
is for exactly one session—there is no bulk approval and newly discovered
sessions need their own review. Each pill represents a distinct review: one
session can have both a Codex approval/input pill and a **QUOTA THRESHOLD** pill.
Codex requests appear first; clicking either pill opens that specific review
with only its own controls. Switching reviews cancels pending confirmation.
Completion pills are suppressed while a quota review remains outstanding and
return once it is handled, if the session is still complete.
The same profile policy controller serves the terminal and writable browser
interfaces. For browser reviews, launch with `--web --web-control` plus the
quota flags. **QUOTA THRESHOLD** pills open a focused review containing only
that session's profile change, just like the terminal. Native Codex requests
remain accessible through their own pills or normal session detail. Follow-up
composers stay hidden while a quota review is pending, preserving existing
drafts; switching reviews cancels pending confirmation. Select **APPLY PROFILE**
or **SKIP**. Apply requires review by default; Skip is immediate. Strict mode
reviews either choice, while `--confirmation none` applies either directly.
Cross-session quota navigation is blocked
while the current session has an unsent draft or a send in progress. Confirmations
bind to the exact session,
current settings, threshold and quota window and expire after 30 seconds.
Read-only `--web` rejects quota-policy flags and exposes no write endpoints.
An explicitly configured `auto` policy runs in the server even if no browser
page is open; it uses the same per-session attempt tracking as the terminal.
The shared app-server's experimental `thread/settings/update` changes subsequent
turns, not a turn already in progress. A queued acknowledgement alone is not
reported as a verified change. Changed settings since review are skipped.

Approved settings remain after Codexometer closes, crashes, or restarts, and
when the quota window changes. Codexometer keeps no model/reasoning/speed
history and never rolls settings back. Change them again in Codex when needed.
Persistence across a Codex/app-server restart is controlled by Codex itself.

On every launch and refresh, Codexometer reads current session settings and
compares them with the eligible target profile. Sessions already at that target
need no approval or update, even after restarting with the same switches. Speed
names are resolved through the model catalogue before comparison; omitted speed
accepts any current speed, while `standard` accepts an unset tier or explicit `default`.
Other sessions require approval in `ask` mode. Skips and attempted-change tracking are
process-local; approval itself is never persisted. Refreshes do not reapply a
profile or overwrite manual changes. Shutdown cancels/drains outstanding work
without sending any restoration calls; an already queued change may still apply.

This feature does not edit `config.toml` or change global Codex defaults. It
requires a Codex version exposing the shared app-server control socket and
experimental `thread/settings/update`. Updates are not atomic with concurrent
settings changes in the Codex UI.

## Experimental browser interface

Keep the terminal experience, or opt into a local Svelte browser dashboard:

> **Before launching:** web mode is experimental and read-only by default, but
> the paired browser can still see potentially sensitive session text, commands
> and paths. Use an updated, dedicated browser profile without extensions, keep
> the pairing link private, and never expose the server through a tunnel or public
> port. Enabling `--web-control` additionally permits session prompts and approval
> decisions and configured quota-profile changes. Read [Browser security and local access](#browser-security-and-local-access)
> before enabling web mode; local-only access does not mean zero risk.

```sh
codexometer --web

# Explore with entirely simulated data
codexometer --web --demo

# Optional stable port; no configurable remote bind address
codexometer --web --web-port 8765
```

1. Run one of these commands and keep that terminal open.
2. Open the private `http://127.0.0.1:PORT/#pair=...` link printed in the terminal
   within five minutes. Terminal output includes an underlined hyperlink; in
   Ghostty on macOS, hold Cmd while clicking. Redirected output remains plain text.
   The application does not automatically launch a browser.
3. Pairing exchanges the one-use secret for a temporary browser capability and
   removes the secret from the visible URL. Do not share the original link.
4. Browse **Quota**, **Sessions**, and **Usage**. Refresh and browser Back/Forward
   work; session-detail URLs support direct navigation in the paired tab.
5. Press Ctrl+C in the launching terminal to stop the server and invalidate access.

This preview is **read-only by default and UK-English-only**, not feature parity with
the terminal. It includes Bars, Pace, Pie and Fuel Tank quota
presentations; reset inventory with disclosed expiry information; local session
telemetry with expandable/full-page context and synchronised activity graphs;
and account history with a daily heatmap, monthly/cumulative bars, a 6/12-month
selector and an accessible data table. Five browser themes are available.
`CODEXOMETER_LANG` continues to configure the terminal, not this preview.

**Pace** plots each window's elapsed quota period horizontally and
0–100% consumption vertically. The bottom-left to top-right diagonal represents
steady consumption: above it means usage is outpacing elapsed time, below it means
headroom. The background fades from red at the top left through amber to green at
the bottom right, and a high-contrast dot marks the current position (last known
consumption against the current elapsed time). **TRACE PATH** is enabled by
default and can be unchecked; it draws a near-black line through successful
quota observations, with a subtly outlined circle marking the first observation.
This is the quota window's observed path,
**not usage attributed to an individual Codex session**, a reconstruction of
earlier history, or a prediction of future use.
Windows without a known duration and reset date cannot be plotted. A separate,
expandable, keyboard-accessible **OBSERVATION DATA** disclosure
supplies the same retained history as text: observation time, elapsed period,
consumed percentage and breaks between segments. It updates alongside the
plotted trail.

Pace preserves the former Zone graph. The former distance-from-safety Pace
view has been removed. Saved `zone` selections and browser `#/quota/zone`
links open the retained graph as Pace; older `consumption-pace` selections
also resolve to it.

The **TREND** selector defaults to **FROM WINDOW START** and can be switched
off. When enough uninterrupted observations exist, it can instead fit recent
velocity over the last 30 minutes, last hour or last 24 hours.
**FROM WINDOW START** uses the whole-window
average: current consumption divided by elapsed quota-period percentage. Its
line starts at the origin, passes through the current dot and extends to the
graph edge; it works immediately without retained history once some time has
elapsed in a known quota window.
The dotted projection starts at the beginning of the selected trend period,
passes through the current dot and continues to the graph edge. It uses
periodic arrows to show direction; its caption estimates consumption at reset or
warns when exhaustion is projected first. Both interfaces colour it green
when projected consumption at reset is at most 100%, dark red otherwise.
Recent periods without enough observed
history remain visible but disabled. This is a linear extrapolation of coarse
whole-percentage observations, not an OpenAI forecast.

Trails are held only in the web server's memory, survive browser reloads and tab
changes, and restart when the server stops. A changed account, reset date or
window duration, a lower consumption reading, a backwards clock or a removed
window starts a fresh trail. Failed reads add no points and leave a break before
the next observation. Each window retains at most 1,500 points: the original start
plus the latest 1,499; the omitted interval is shown as a gap. Readings between
polls are not known. Account-change isolation depends on the account identity
available from the existing reader.

### Browser Sessions command centre

Use **Filter sessions** and the status selector for live rows. **Saved sessions**
opens a separate, name-only search with last-updated ages and Markdown previews,
including in read-only mode. Browsing does not load a live thread or affect
Session Totals. Turn on `--web-control` to resume a saved session from its
preview or use **New session** to send a first message. See
[Finding an older conversation](#finding-an-older-conversation) for server requirements.

- **SESSION TOTALS** shows observed tokens and the number of currently listed
  sessions, plus separate working, awaiting-approval, awaiting-input and inferred
  check counts. Parent counters already include linked agents; they are summed
  once. These are not account-wide or permanent cumulative totals: removing a
  session from the observation can reduce the sum. On stale data, token/session
  totals are labelled last-known and live state counts become unavailable (—).
- Select a session by clicking its directory/name, or use **↑ / ↓**. The selected
  row allows twice as much reply-text height as its neighbours. Deliberate selection
  in wide mode marks the visible latest reply read after three seconds; full-page
  Detail opens mark it read immediately. Read-only mode never sends receipts.
- **[ (C)OPY ]** copies visible reply/activity text from split, wide or full-page
  detail, including while Codex is working and in read-only mode. `C` targets the
  selected visible detail; typing and native Ctrl/Cmd+C retain their normal behaviour.
  This is a browser-local clipboard write, not a Codex/server action, and does not
  require `--web-control` or clipboard-read permission. It copies a snapshot of the
  bounded, sanitized text already displayed, including offscreen content, not an
  unlimited transcript or separate approval commands. A stale observation can still
  be copied but is not current state. If the browser denies clipboard access, a
  message suggests selecting and copying the text manually. Clipboard history and
  other apps with clipboard access are outside Codexometer's control.
- Use **← / →** or the row's arrow buttons to move through **graph only → split
  detail and graph → wide detail → full-page detail**. Each row has its own layout.
- **Escape** or **← ALL SESSIONS** returns from full-page detail to that session's
  wide detail row. **C(Y)CLE** or `y` first matches all listed rows to the most
  detailed current row, then cycles **graph → split → wide → graph** in unison,
  without opening a full-page session. It clears listed rows’ individual overrides
  and sets the default for newly observed sessions too. Bulk cycling does not
  acknowledge unread results. Keyboard cycling is unavailable while typing or in full detail. This global default is
  independent of the 100-entry saved per-session history. Narrow screens stack panels.
- Attention links jump to the relevant session. Approval indicators remain
  outside scrollable reply text; available commands are separated from their
  justification. Missing commands are explicitly labelled, never reconstructed.
- **INPUT NEEDED / APPROVAL NEEDED** represent observed signals; **MODEL BUSY /
  MODEL UNAVAILABLE / CAPACITY RESTRICTED / TURN FAILED** represent confirmed turn
  errors and appear in **ERRORS**, with the observed explanation in detail.
  Retrying errors do not raise failure pills.
  **CHECK SESSION**
  is labelled inferred inactivity and is not proof that a reply is required.
  **TURN COMPLETE** is informational. Disconnection or failed session refresh
  suppresses live attention indicators and marks the display stale.
- **CONTEXT SOURCE** describes the reply/command source, not necessarily the
  provenance of the grouped session's status. No additional daemon certainty is
  inferred from a LOCAL or app-server context label. The existing reader's
  shared-daemon/fallback limitations still apply.

The browser remembers its theme, last primary tab, quota view, selected session
and up to 100 per-session row layouts. Pairing opens the saved primary tab;
explicit deep links take precedence. Full-page detail returns via its URL on
reload, but a fresh pairing opens the Sessions list. Clicking CODEXOMETER still
returns to Quota → Bars. These preferences use browser localStorage on the same
origin; **use a fixed `--web-port` to retain them across server restarts** because
the automatically selected port may change. Blocked storage falls back to
in-memory preferences. Clear this site's browser data to forget them (this also
removes browser pairing access). No replies, commands, usage trails or Codex
credentials are stored in localStorage; the saved selection/layouts do contain
session IDs. Navigation and layout controls never send actions to Codex.

The browser uses a compact dashboard layout: quota plots share the available
width and height below the tabs. Pie charts retain their circular shape, while
Pace scales each axis independently and keeps text legible. On short
windows or with many quota windows, content scrolls without hiding the footer
controls or shrinking plots below a readable minimum.

Benchmark execution and quota-reset redemption are **not exposed by the web
server**. Starting and resuming sessions, approvals and prompts require the
explicit opt-in described below. Use Codex or the terminal interface for other
actions. Quota API-equivalent
learning, status scoring, pricing readouts and other terminal-only controls
are intentionally deferred; the web interface does not invent replacements.

The same existing Codex readers provide the data and the same local/shared-daemon
limitations apply. The browser cannot reveal an approval command missing from
the source. Session counters measure tokens observed since this **web process**
started, not session lifetime or account totals; linked child agents are grouped
by the existing reader. Graphs collect up to 120 samples, approximately one hour,
at 30-second intervals with automatic scaling. Initial samples establish a
baseline, not historical usage. Delayed polls after sleep can cover longer
intervals. Session text can contain private source code, paths or secrets.

Quota refresh defaults to one minute (`--refresh`, minimum ten seconds in web
mode); sessions poll every two seconds and account history every five minutes.
Polls wait for each read to finish before scheduling the next, avoiding overlap.
One collector set serves all connected browser views; changing routes does not
start additional Codex readers. Updates use an authenticated event stream with
full snapshots on reconnect. Refresh errors and disconnections are labelled;
cached observations are not proof that a session is still working. Account
history is hidden unless its account matches the current successful quota read.

### Scheduled session follow-ups (experimental)

<details>
<summary>See the in-pane scheduler in Ultraviolet</summary>

![Scheduled follow-up form in Ultraviolet, with trigger selection, a two-hour-thirty-minute delay and the composer anchored below](assets/screenshots/scheduler.png)

_Synthetic draft; no scheduled job is submitted._

</details>

In **Sessions → full detail**, use **Ctrl+S** (or click **Schedule** on the
composer's key-hint line) to schedule a follow-up for an idle shared app-server session.
Ordinary composers omit a redundant heading; the box title identifies the
session. Active turns retain animated dots above the input (above FOLLOW-UPS
when the queue is visible), while structured
questions retain their question heading and answer progress. Schedule/Close
Schedule buttons keep their full labels when space allows, truncating hints first.
The form replaces the conversation area inside the existing detail pane, not
the dashboard. The composer stays anchored below it; on shorter terminals the
form scrolls with the mouse wheel and follows keyboard focus. Esc or Ctrl+S
returns to the conversation, preserving a new follow-up draft. Cancelling an
edit to a saved trigger leaves that trigger and any separate reply draft intact.
Normal Enter-to-send is immediate by default; `--confirmation require` adds
a review of the exact draft before sending. The structured form offers **after quota
refresh**, a delay in hours/minutes, or a calendar date and local time. Use Tab to
move between visible fields (Shift+Tab goes back), arrows to adjust, digits to
enter hours/minutes, and Page Up/Down to change calendar month. Calendar arrows
move by day or week. Enter advances through fields and activates the selected
**Confirm schedule** or **Back** button. Escape returns without saving and leaves
an existing trigger intact. The calendar shows
the local timezone and UTC offset; check the displayed time around daylight-saving
changes. Scheduling and queue controls use the selected interface language;
translated calendars use numeric months/dates and localised weekday labels.
Hover highlights the individual control without changing the selected trigger.
The dashboard tabs, attention pills and footer remain usable while editing;
navigating away retains the unsaved form in memory for that session. Explicit
Back/Esc still cancels an edit. Editing or deleting a native queued message also
stays inside the detail pane; Tab/Shift+Tab selects its controls, Enter submits
the selected action and Esc cancels. Strict mode adds review before committing
an ordinary edit; deletion keeps its existing review unless confirmation is
disabled.

Writable web mode offers the same triggers in the full-detail composer, with the
browser's date/time picker and a separate review/confirmation step by default.
`--confirmation none` skips that extra step. Read-only web
mode cannot create or access scheduled prompts. Both composers have a subtle
theme-coloured background.

For a goal, use **Resume after quota recovery** in `/goal` rather than scheduling
`/goal resume` as message text. See [Resume a goal after quota recovery](#resume-goal-after-quota) for how the
trigger arms and disarms.

- **One pending follow-up per session.** Saving an edit replaces it. The
  **TRIGGER SET** label replaces **TURN COMPLETE** in the session status and terminal
  pill while a follow-up is queued; it is not repeated beside the token count.
  Working and attention-needed statuses remain unchanged. Removing or sending
  the trigger restores the underlying status. Full detail retains the saved prompt
  and trigger information.
  The full-detail border shows the current state; the body uses content labels
  such as **LAST REPLY** rather than repeating that state.
  Its terminal attention pill comes after TURN COMPLETE, at the lowest priority.
  Click the pill or the label in the session's left-hand box to open that session's
  detail page with the saved prompt, timing and actions; web provides equivalent
  detail links. Use **Ctrl+S** or **Edit** there to amend the schedule.
  Dismissing a terminal session row does not hide its pending-trigger pill or
  cancel the request; clicking that pill restores the row and opens its detail page.
- On narrow or short terminals, a **[ FOLLOW-UPS · n ]** badge (or **[Q:n]**
  when space is especially tight) appears if the normal list does not fit.
  It counts queued prompts, scheduled prompts and scheduled goal resumes, not
  steers already sent. Click the badge or press **Alt+Q** for the selected
  session, then use arrow keys, Page Up/Down or the mouse wheel to navigate.
  **Esc**, **Close** or clicking the badge again closes the list without
  cancelling anything or clearing the composer draft.
- Terminal detail shows the saved prompt as a scheduled entry in **FOLLOW-UPS**,
  above the ordinary composer, with the local date/time and timezone or quota
  recovery condition. **EDIT** opens the existing scheduling form. Actual sending
  can be late: the target session must be idle and quota must be available.
  The scheduling form previews the exact local date/time for both **IN** and
  **AT**, including timezone; delay starts when saved. Invalid messages/times
  show an explanation before saving. Existing triggers use **SAVE CHANGES**.
  Terminal keyboard hints follow the focused field; the selected trigger stays
  underlined when unfocused and filled when focused.
  **Ctrl+S** edits; **Ctrl+D** deletes the trigger. Strict mode reviews deletion
  before cancelling the saved job. **Ctrl+N** requests
  **Send now**, followed by **Ctrl+Y** or a confirmation click by default;
  `--confirmation none` skips the extra step. Escape cancels an armed confirmation. These actions also have clickable buttons. Send now remains
  disabled without fresh available quota and an eligible idle session. It shares
  the automatic dispatch guard so the same trigger cannot send twice. Editing
  invalidates older Send now confirmations. Approval/question controls retain
  priority over the pending-trigger controls.
- Writable web detail provides **Edit · Ctrl+S**, **Delete trigger** and separately
  confirmed **Send now** by default. Strict mode also reviews **Delete trigger**;
  `--confirmation none` skips extra review. Standard Tab/Shift+Tab and native form
  keyboard controls
  cover the entire web form. Back leaves the existing trigger unchanged.
  Browser editing does not pause the saved trigger. If it is changed, deleted or
  sent while you edit, the old edit cannot overwrite or recreate it: go back and
  reopen the current trigger. Edits are checked against the exact saved job.
  Active approval/question and quota-profile review panes omit unrelated saved
  follow-up text, without deleting the queued trigger.
- **Memory only:** keep the Codexometer process running. Quitting, restarting or
  crashing cancels its queue; it is not a durable background scheduler. Separate
  Codexometer processes have separate queues. Closing a browser tab alone does
  not stop the web server or its pending requests.
- Sending requires a fresh quota snapshot, the same account and workspace
  (when a workspace ID is reported), and an authoritative
  idle follow-up capability from the connected shared app-server. Approval,
  question and quota-threshold reviews are not bypassed. Closed/unavailable
  sessions wait until eligible or until you cancel them. A due request can send
  late after the session becomes idle or the computer resumes.
- **After quota refresh** checks actual quota recovery; reaching a predicted reset
  time alone is insufficient. All reported quota windows must have capacity, with
  no reported spend-control/limit block. If Codex reports its ordinary-usage
  signal, it must explicitly allow usage before this automatic trigger fires.
  An unknown result keeps it waiting. This can conservatively wait for a bucket
  unrelated to the selected model. No reset credit is redeemed automatically.
  Choosing this trigger when quota is already available sends when next eligible.
- Requests follow the session's model, reasoning and speed settings at dispatch;
  no temporary overrides or natural-language time parsing are provided. Sending
  starts ordinary Codex work and can consume quota and run tools under that
  session's permissions. An uncertain send is retained for inspection and **never
  automatically retried**; check Codex before cancelling and scheduling again.
  A local preflight deferral known to have sent nothing remains pending instead.
  Completed entries are pruned when scheduling new work, so they do not consume
  the pending-queue limit.

### Optional browser session control

```sh
# Read-only remains the default
codexometer --web

# Explicitly grant the paired browser session-control access for this launch
codexometer --web --web-control

# Safely try the simulated approval; no command runs
codexometer --web --web-control --demo

# Optional: automatically change subsequent-turn profiles at a quota threshold
codexometer --web --web-control --quota-step-down 80:gpt-5.6-sol:medium:standard:auto
```

The header and launching terminal clearly identify **SESSION CONTROL** mode.
The flag is not saved as a preference and cannot be enabled by a browser request.
Without it, the control endpoints do not exist, even if Codex supports actions.
This permission applies to the paired browser capability for that server launch;
there is no separate read-only pairing link on a control-enabled server.

1. Follow [Recommended Codex CLI setup](#recommended-codex-cli-setup): install the
   managed standalone Codex CLI, start its local app-server daemon and connect
   the CLI sessions to that daemon. Merely starting a daemon does not migrate
   already-running local CLI sessions. Existing local-only sessions still supply
   best-effort telemetry, but cannot supply browser approval/prompt capabilities.
2. Launch with `--web --web-control` and open its private pairing link.
3. Open **Sessions → FULL DETAIL** for the intended session. Controls appear only
   for a supported, currently live request or an idle thread offering a follow-up.
   Inferred inactivity, old reply text and a TURN COMPLETE label alone do not
   grant permission to send anything. Unsupported requests remain **reply in Codex**.
4. Check the target thread (including a linked agent where applicable), working
   directory and exact command. Select one of the actual supported decisions,
   answer the input questions, or write a follow-up. Session-wide and persistent
   prefix grants are explicitly marked and show the supplied prefix details.
5. Use the displayed send/decision button. Actions requiring review show
   **REVIEW BEFORE SENDING**, then a separate **CONFIRM** button with a 30-second
   expiry. Cancel returns to editing; Enter in a text area inserts a newline,
   never submits. `--confirmation require` adds this review to every substantive
   decision, including one-time approvals, ordinary replies and declines.

The server binds preparation to the exact session, source request, chosen option
and answers. Confirmation rechecks the offer against current reader/provider
state; missing/failed observations or observations older than ten seconds fail
closed. The existing Codex clients also validate connection-local, one-use
capabilities; follow-ups recheck the thread is idle before starting a turn.
The server consumes confirmation before dispatch. Double-clicks/replays cannot
resend it, and failed or ambiguous sends **are never automatically retried**:
check Codex before deciding what to do next. An acknowledgement means a decision
or text was sent, not that Codex finished successfully. Sending a follow-up may
start work and consume quota; approving a command can let that work proceed.

Only full-page detail has write controls in this tranche. Drafts and confirmations
are scoped to that session/request, cleared on navigation or request changes, and
never saved in display preferences. Secret question answers use masked inputs.
Go retains at most one prepared action per server for up to 30 seconds; a new
preparation replaces the previous one. Raw Codex request tokens stay in Go;
the browser receives opaque web offer/confirmation identifiers, not reusable
Codex credentials. No actions run merely by opening a page or reconnecting;
explicit launch-time `auto` quota policies run independently of browser navigation.

### Browser security and local access

See [the local interface security checklist](SECURITY.md) for maintainer rules,
request/resource limits, terminal control-sequence handling and CI-only Go/npm
vulnerability checks. These checks add no application startup or runtime cost.

- The server binds **only `127.0.0.1`**. Remote/LAN hosting, reverse proxies,
  tunnelling and exposing the port publicly are unsupported. There is no web
  listener or browser collector during a normal terminal launch.
- The one-use pairing link expires after five minutes. Its browser capability
  expires after eight hours or on server restart. Restart `--web` for a fresh
  pairing link if it expires or you need to pair a different browser.
- The temporary capability is kept in the paired tab's **sessionStorage** so
  reload works; it is sent in an Authorization header, never a cookie or URL
  query. It is not a Codex credential. A fresh independent tab does not
  automatically inherit access. Browser tab/session restoration may retain
  sessionStorage, so closing a tab is not a reliable revocation mechanism;
  stopping the server is. If browser storage is blocked, access is memory-only
  and reloading will require a new pairing link.
- Codex authentication, account fingerprints and raw approval/input capabilities
  stay in Go. The browser receives explicit presentation/action fields, not raw client
  objects or upstream error strings. No session content is saved by the web
  server on disk. Display preferences and session layout/selection IDs use
  localStorage as described above; observation trails remain in server memory.
- Exact Host, Origin and Fetch Metadata checks reject rebinding and cross-origin
  access, including other localhost ports. Pairing requires same-origin JSON;
  protected reads require the bearer capability. Control requests also require
  same-origin JSON and bearer authorization. CORS is not enabled; control routes
  exist only when launched with `--web-control`.
- Responses use `no-store`, `no-referrer`, `nosniff` and a restrictive Content
  Security Policy with framing disabled. Replies can display Markdown emphasis,
  inline code and tables using fixed UI elements and escaped text. Reply text is
  never inserted as raw HTML; commands and diffs stay literal.
  No CDN assets, analytics or external reply
  images are loaded. Inline CSS is allowed for responsive gauges; inline scripts
  and JavaScript evaluation are not.

Local HTTP is deliberate for loopback delivery; it does not offer HTTPS transport
protection if forwarded elsewhere. These protections do not defend against
malware running as your user, a compromised browser, or extensions with access
to the page. Keep sensitive sessions out of screenshots and shared displays.

Read-only mode prevents browser control actions; it does **not** make session
content non-sensitive. The paired browser receives session text, commands and
paths, which may reveal private project information or secrets included in that
text. The browser-profile, extension and access precautions below apply to
read-only viewing as well as opt-in control.

**Good practice for browser mode, including opt-in writes:**

- Enable `--web-control` only when you need it; use ordinary `--web` for viewing.
  Restart without the control flag when finished rather than leaving it enabled.
- Use an updated browser and a **dedicated profile with no extensions**. Extensions
  allowed to access the page may read session text or act through your paired
  access. Private/incognito mode is not an equivalent guarantee: extensions can
  be enabled there too. This reduces exposure, not all browser risk.
- Keep the server local: no LAN sharing, tunnels, reverse proxies or public port
  forwarding. Keep the original pairing link private and lock your computer when
  away. A normal website must not be given your pairing link or bearer token.
- Before confirming, verify the session, working directory, exact command and
  permission scope. Prefer a one-time grant over session-wide or persistent
  permission when appropriate. Generated explanations are **not proof of safety**.
- Keep Codex's sandbox and approval protections enabled; do not weaken them to
  make browser controls appear. If an action is unavailable, inspect it in Codex.
- Stop the server with Ctrl+C to revoke access. Closing the browser tab alone
  is insufficient. On an uncertain send outcome, inspect Codex before trying again.

In plain English: opting in lets the paired browser send instructions and
approval decisions to your Codex sessions, which may run commands or change files
within their permissions. A compromised browser/profile or malicious code executing
inside this application's origin could misuse that access; cross-site checks and
confirmations cannot protect against code already running as the application.
The terminal avoids that browser-specific attack surface, but its risk is not
zero: local malware, unsafe approvals and compromised dependencies still matter.

On Ubuntu/WSL, try the exact printed `127.0.0.1` URL in your Windows browser;
this depends on your WSL localhost-forwarding configuration. Native Windows,
macOS and Linux use the same loopback design. Do not substitute a LAN address or
disable the host checks as a workaround. Windows/WSL and Safari should still be
treated as experimental until verified on your particular setup.

### Web development and terminal regression protection

The browser uses **Svelte + TypeScript + Vite**, a small hash router and CSS/SVG
visualisations. Production assets are embedded in the Go executable. Release
archives and `go install` remain standalone: end users need no Node runtime,
frontend server or separate asset directory. The committed production bundle
also means ordinary Go builds do not require an npm install.

Frontend contributors need Node 24 and npm:

```sh
make web-build           # npm ci, Svelte/TypeScript checks, regenerate assets
make build               # embed the new assets in the local executable
cd web
npx playwright install chromium
npm test                 # real browser tests against ../codexometer --web --demo
```

Commit `web/package-lock.json` and regenerated `internal/web/dist` together with
source changes. CI rebuilds the frontend and rejects stale generated assets,
then runs browser tests against the production Go server, including its CSP.
Frontend tests use simulated data only. Never point test traces or screenshots
at real private sessions.

Quota-profile selection, matching, attempt tracking and verified application
live in a shared Go controller used by both presentations. Browser authentication
and confirmations remain in the web adapter; terminal layout and interactions
remain in the TUI. Existing regression tests cover English presentation across themes
and sizes, localisation, responsive layouts, mouse hit regions, session
navigation, approvals, reset confirmation and quota learning. Additional launch
tests ensure `--web` cannot start the terminal or benchmark discovery and normal
launches never start web mode. CI retains race-instrumented tests and coverage,
vet and build checks on Linux, macOS and Windows; browser tests currently run Chromium
on Linux. These checks provide regression evidence, not a guarantee that every
terminal emulator or OS/browser combination is covered.

## Redeeming a banked quota reset

On the Quota tab, `[ RESET // N ]` appears at the top right when a recent
quota reading reports available banked resets, the account is verified, and
at least one displayed quota window is **80% consumed or higher**, or a known
available reset expires within the warning lead time (**72 hours** by default;
configure with `--reset-warning-hours`). In the dedicated **Resets**
view, the usage threshold does not apply.
Set another threshold with `./codexometer --reset-threshold 60` (whole percentages
from 0 to 100). For testing, `./codexometer --reset-threshold 0` bypasses the
consumption threshold; an available credit and verified, fresh account data
are still required. The default is 80 when the flag is omitted.
It moves below the main tabs on narrow terminals. Click once to open Resets and reveal
`[ CONFIRM RESET ]`, then click again within ten seconds to redeem one reset.
`Esc` or changing tabs cancels confirmation. Redemption refreshes eligible
quota windows and changes the weekly reset schedule; it does not add quota
on top of the existing allowance.

Codexometer uses the prevailing Codex login and the
[official app-server](https://learn.chatgpt.com/docs/app-server#8-earned-rate-limit-resets-chatgpt)
`account/rateLimitResetCredit/consume` method. A shared daemon is not required.
Older servers that do not report reset availability leave the button hidden.
The button is disabled during submission, and quota/count data is fetched
again afterward. If the result is uncertain, `[ RETRY RESET ]` repeats the
same attempt identifier and selected credit ID, with another confirmation, to avoid consuming a second
reset. Keep Codexometer open to retain that retry identifier. Check Codex's
Usage page before attempting another reset after restarting the application.

## Release builds

GoReleaser builds Linux, macOS, and Windows archives for AMD64 and ARM64 with
CGo disabled. Unix releases are `.tar.gz`; Windows releases are `.zip`; every
release also includes `checksums.txt`.

```sh
make release-snapshot
```

That local snapshot requires GoReleaser. Publishing is deliberately confined to
the `Release` GitHub Actions workflow: a semantic `v*` tag must resolve to a
commit reachable from `main`, pass the full Linux/macOS/Windows test matrix, and
remain unchanged between validation and publication.

Before tagging **every release**, compare the user-visible changes since the
previous tag with this README and the [forum intro](intro-post.md). If command
behaviour changed, update the [slash-command audit](docs/slash-command-support.md)
too. Documentation can land in separate `DOC:` commits before the tag. Use the
same comparison for the [release highlights](https://github.com/merefield/codexometer/releases):
describe what shipped, not intermediate PR iterations.

Update `internal/version/VERSION`, run
`make screenshots`, visually check the hero and feature images, and commit the
refreshed `assets/screenshots/` alongside the version bump. CI checks that the
images still match the current TUI; release validation also rejects a stale
version, changed capture tooling or modified images. See the
[repeatable screenshot workflow](tools/screenshots/README.md) for one-time setup
and the release checklist. The captures need no Codex login or model calls.

## Versioning

Codexometer follows semantic versioning. The maintained source version lives in
[`internal/version/VERSION`](internal/version/VERSION), and the release workflow
requires its Git tag to match. Go automatically embeds an exact tag in binaries
built with `go install github.com/merefield/codexometer@vX.Y.Z`.

The resolver uses the first version available in this order:

1. a link-time value, such as the nearest Git description injected by
   `make build`;
2. Go's embedded module version—an exact tag for a release build or, when Go
   supplies one, a pseudo-version such as
   `X.Y.Z-0.<timestamp>-<commit>[+dirty]`;
3. for a local checkout whose module version is `(devel)`, a VCS fallback in
   the explicit form `<source-version>-dev+<commit>[.dirty]`;
4. the maintained value in `internal/version/VERSION` when no build or VCS
   identity is available.

The leading `v` used by Git tags and Go module versions is removed in every
case. The VCS fallback is a Codexometer development identity, not a Go
pseudo-version.

The dashboard masthead, app-server client metadata, and both CLI flags all use
that one resolved value. The flags report it and exit without starting the
interface:

```sh
codexometer -v
codexometer --version
```

Release automation can override the source-build fallback without editing code:

```sh
go build -ldflags="-s -w -X github.com/merefield/codexometer/internal/version.buildVersion=vX.Y.Z" .
```

## How refresh works

At startup and on each refresh, Codexometer:

1. starts `codex app-server --stdio`;
2. performs the app-server initialization handshake;
3. requests `account/rateLimits/read`;
4. renders every returned limit bucket and window;
5. shuts down the short-lived app-server process.

Automatic refreshes occur once a minute unless `--refresh` changes the
interval. Pressing `r` refreshes immediately. If a refresh fails after valid
data has already been displayed, Codexometer retains the last snapshot and
marks it as stale instead of blanking the dashboard.

Session monitoring starts with Codexometer and checks appended local token telemetry
once per second while sessions are active, relaxing to once every five seconds
when none are active. It groups explicit agent descendants under their root and
rolls each root's observed deltas into synchronized graph buckets. It also updates the
three compact response-cycle statistics without retaining response content. A
bucket closes only after the boundary telemetry read completes; its heading
reports the actual observed duration when scheduling or first-session detection
makes it shorter or longer than 30 seconds. These reads do not contact OpenAI or
invoke a model.
On Unix systems, these reads also probe the default shared app-server control
socket. Exact thread-status results are cached for five seconds to avoid
repeating the same per-thread requests on every active poll. When present, its
loaded-thread runtime statuses make attention badges exact; when absent or
unreachable, Codexometer silently uses the local rollout and writer-lock
fallback described above. Graph history is bounded to the latest 4,096 samples.
Reset performs a fresh local read and clears the measurement and graphs before
establishing a new baseline.

## Troubleshooting

### Capture operational errors

Logging is off by default. Enable it before reproducing an issue:

```sh
codexometer --error-log ./error.log
codexometer --error-log ./error.log --verbose
# The same switches work in browser mode:
codexometer --web --error-log ./error.log --verbose
```

The standard Go structured logger writes JSON lines directly to the requested
file, never over the terminal UI. Errors include timestamp, source, operation,
safe error type/category and RPC code when available. Configuration-access
failures include the exact attempted path, OS error (such as permission denied)
and a short session identifier. Verbose mode additionally identifies whether
coverage used effective daemon state or local configuration, missing optional
files (normal), successful config checks and application start/stop.

For `INCOMPLETE COVERAGE // SESSION …: background usage configuration could not
be read`, find the corresponding `local-config` entry: `msg` identifies `stat`,
`open` or `read`, and `path` / `error` identify the failing file and OS cause.
Malformed TOML and oversized files receive separate operation labels without
dumping their contents. Logging does not change the coverage guard or repair
permissions, and cannot reconstruct errors that happened before it was enabled.

The file appends until it would exceed **2 MiB**, then discards its older entries
and continues with recent diagnostics; no backup files are created. Identical
events are rate-limited to once a minute, with the suppressed-repeat count on
the next occurrence. Use a separate path per running instance. The parent
directory must exist; an explicitly requested unavailable log, symlink or
non-regular target fails at startup. File permissions are restricted to `0600`
where supported; on Windows, access also depends on the parent directory's ACL.
Later log write/close errors are reported when the interface exits.

Prompts, replies, config contents, credentials, pairing links, request/response
bodies and arbitrary upstream error messages are not logged. Such errors retain
their type/category and code, not their potentially sensitive text. Paths can
still reveal usernames/project names: review logs before sharing them. `--verbose`
requires `--error-log` and does not enable network access or browser writes.

### `Codex CLI not found`

Confirm that `codex --version` works in the same shell. Otherwise use
`--codex PATH`.

### Authentication check fails

Run:

```sh
codex login status
codexometer --check-auth
```

Codex rate-limit data requires a ChatGPT-backed Codex login. An API-key login
uses API billing and rate limits instead of ChatGPT subscription windows.

### Colors or symbols look wrong

Use a terminal with true-color and Unicode support, such as Windows Terminal,
macOS Terminal on Tahoe (26) or newer, iTerm2, or a modern Linux terminal. Ensure
the selected font includes block, arrow, and emoji glyphs. Local Apple Terminal
on Tahoe or newer is recognised as true-colour even when an existing profile
still advertises `xterm-256color`; older versions retain automatic colour fallback.
An explicit `COLORTERM` or colour-disable preference is respected, and remote or
multiplexed sessions retain normal capability detection. For a one-off 256-colour
comparison, use `TERM=xterm-256color COLORTERM=256color codexometer`.

The full-screen dashboard paints its theme background across panels, borders,
buttons and surrounding space without changing the Terminal profile. Inline mode
paints only its own content. Editor tints and button highlights remain distinct.
Small gaps in box-character joins can still depend on the font and size; try a
slightly larger font and an opaque Terminal profile.

### Approval badge without decision buttons

Click the approval pill in Sessions to open the complete review. Decision buttons
use solid fills and show their keyboard shortcuts. Compact session panes show
an `APPROVAL — OPEN DETAIL →` link when the complete request and controls cannot
fit. Local or unsupported requests explain why they must be handled in Codex;
a badge alone does not guarantee that a live approval can be answered here.

### The terminal is too small

Codexometer adapts its header and meter widths, but rich gauges need enough
rows to display every quota window. Increase the pane height or press `v` in
Quota to return to the compact default Bars view.

### Sessions remains at zero

Sessions observes rollout telemetry under the same `CODEX_HOME` visible to
the Codexometer process. Confirm that the Codex session doing work is local and
uses that home. A native Windows Codex session and a native Windows Codexometer
normally share the same user profile; WSL and native Windows have different
homes unless `CODEX_HOME` is deliberately shared. Cloud activity and sessions on
other machines are not visible. Usage is generally appended after a model
response reports its token totals, so a currently streaming response may not
appear until its next telemetry event.

## Roadmap

Potential terminal Sessions follow-ups (not implemented):

- **Remember session visibility across restarts.** Persist dismissed rows using
  durable activity markers, not connection-local counters or approval tokens.
  Restore them on genuine new activity or verified pending approval, with a
  conservative fallback that favours showing a session needing attention.
- **Remember the Sessions workspace.** Restore the selected session and each
  session's detail level, alongside visibility. Handle missing sessions and
  smaller terminals gracefully; restoring the layout must not restore editor
  focus, unsent drafts, or armed approval confirmations. Session identifiers
  would become persisted data and the saved-preferences documentation would
  need updating accordingly.

The terminal saves the main tab, Quota view and global Sessions detail level,
but not session selection, per-session detail levels or dismissals. The browser
already remembers the selected session and up to 100 per-session row layouts
on the same origin.

### Session-command roadmap

The [slash-command support audit](docs/slash-command-support.md#recommended-delivery-order)
is the canonical prioritised backlog. Basic thread creation, saved-session resume,
linked-agent inspection and read-only background terminal listing shipped in
v0.34.0. The next proposals are read-only `/status` and `/warnings`, followed
by compaction and reviewed background-terminal stopping. A native-style
`/new` command and a reviewed `/fork` can build on the shipped draft and handoff
workflow; full project-context transitions still need a separate design.
These are proposals, not delivery commitments.

### Go 1.27 follow-ups

The Go 1.27 toolchain upgrades do not implement the work below. These are
potential follow-ups, prioritised for reliability and maintainability rather
than changing the dashboard's behaviour. The underlying capabilities arrived
in [Go 1.27](https://go.dev/doc/go1.27); the project uses Go 1.27.5.

1. **Measure and optimise session JSON processing.** Benchmark representative
   large rollout histories and live app-server event streams, including CPU,
   allocations and time to populate Sessions. Establish the benefit of the new
   implementation behind the existing `encoding/json` API before considering
   targeted streaming or parsing changes. Preserve missing/null distinctions,
   forward-compatible fields and accounting semantics; do not promise a speedup
   without measurements.
2. **Detect leaked background workers.** Use the stable `goroutineleak` profile
   in development diagnostics and reconnect/cancellation soak tests, covering
   daemon subscriptions, benchmark cancellation and web-client disconnects.
   Keep diagnostics opt-in and private: do not expose a public profiling endpoint
   or put session content/credentials in profiling labels. The detector cannot
   identify every kind of leak and is not a substitute for lifecycle tests.
3. **Make timing/network tests more deterministic.** Evaluate
   `httptest.NewTestServer` with `testing/synctest` and its `Sleep` helper for
   HTTP timeouts, refresh scheduling and cancellation. Replace applicable
   wall-clock waits with controlled time; retain real socket, WebSocket and
   platform integration tests where simulated networking is insufficient.
4. **Harden browser control-request decoding selectively.** Evaluate explicit
   `encoding/json/v2` decoding for write-mode requests to reject duplicate
   object keys and invalid UTF-8. Add compatibility/security regressions before
   changing defaults, and preserve body limits, unknown-field policy, single-
   value validation and approval safeguards. Avoid a blanket JSON migration
   across upstream Codex responses and local telemetry.
5. **Simplify typed client plumbing where it removes duplication.** Evaluate
   generic methods for repeated request/response decoding while preserving
   cancellation, error handling and notification routing. Adopt only where
   clearer than existing helpers; avoid a new abstraction layer merely to use
   the language feature. Generic methods cannot implement interface methods.

These follow-ups benefit the shared core and/or web backend; they must preserve
terminal responsiveness and standalone distribution. Experimental SIMD and
broad rewrites are not planned. A toolchain upgrade alone neither supplies new
OpenAI telemetry nor improves quota-estimation accuracy.

## Development

### Shared logic and browser contracts

Business rules belong in the Go core, not in a second renderer-specific
implementation. Backend quota windows use `codex.Meter.Key()` (limit ID, kind
and primary/secondary slot), never a mutable label. Session status and bounded
counter samples also share Go projections; each interface retains its own
selection, measurement baseline and display preferences.

`internal/quotaestimate` owns process-local API-EQ learning independently of
terminal geometry, colours and translations. `internal/quotagraph` supplies
coverage, regression, clipping and numeric Pace geometry to both interfaces.
Browser Pace geometry is tied to the quota observation's timestamp, not a
separately advancing browser clock; live reset timelines and countdown labels
still advance normally. Quota health, reset gauges and graph geometry share
elapsed-cycle calculations. Usage dimensions, historical warning thresholds,
breakdown ordering, units and relative bar scales are owned in Go, including
fractional totals and the distinction between missing and zero data.

Browser types, the local slash-command catalogue and numerical browser fixtures
are generated from the **browser-safe** Go contracts. Refresh them after a
contract or projector change:

```sh
make web-contracts
```

Ordinary Go tests check these generated files without rewriting them. Generate
from the safe projections, never raw session/client structs containing approval
capabilities or credentials. Chromium tests consume Go-produced numerical
fixtures; they do not implement another version of the calculations. No new
runtime dependency or framework is required. Terminal and SVG drawing remain
separate, as do browser-only security checks and transport-specific lifecycles.

Format, test, and vet the project:

```sh
gofmt -w .
go test ./...
go vet ./...
```

Measure test coverage:

```sh
go test -cover ./...
```

CI and release workflows run the core suite and localisation matrix separately,
giving each its own explicit ten-minute package timeout without dropping tests,
locales, coverage instrumentation or race detection:

```sh
go test -race -cover -timeout 10m -skip '^TestLocalisedScreens$' ./...
go test -race -cover -timeout 10m -run '^TestLocalisedScreens$' ./internal/ui
```

An optional Unix integration check verifies the installed Codex against the
0.164.0 baseline, 0.166.0, 0.167.0, 0.167.1, 0.167.2, 0.168.0, 0.169.0 or 0.170.0, including negotiated
compressed WebSocket RPC:

```sh
CODEXOMETER_TEST_CODEX_VERSION=0.170.0 go test ./internal/codex -run '^TestNativeCodexCompression$' -count=1
```

Use `0.164.0` when that version is on `PATH`; the existing
`CODEXOMETER_TEST_CODEX_164=1` invocation is also retained. The check uses an empty
temporary Codex home, no user credentials and no model requests. Normal CI uses
hermetic protocol fixtures and does not require an installed Codex CLI.

All 17 locale options run the complete localised-screen suite in isolated test
subprocesses, with at most two locale workers active at once. Each child has a
three-minute test timeout and an outer four-minute process deadline. CI uploads
JSON test results, including per-locale helper timings, for seven days even on
failure. The overall Go job is bounded to 25 minutes. Superseded ordinary CI runs
are cancelled; release runs are not. Benchmark timeout-recovery tests use Go's
virtual clock rather than depending on millisecond wall-clock scheduling.

Codexometer uses:

- Go 1.27.5+
- Bubble Tea v2 for the terminal event loop and declarative terminal modes
- Lip Gloss v2 for adaptive ANSI styling and layout
- Starlark for deterministic, hermetic benchmark-code evaluation
- Codex app-server JSON-RPC for authenticated quota data
- Local Codex rollout `token_count` records for live Sessions telemetry

### Duplication checks

The standalone **Duplication ratchet** CI job uses pinned jscpd to keep production
clone counts, duplicated lines and duplicated tokens equal or lower. It runs in
parallel with Go/web tests; test-source duplication is reported but not gated.
There are no LLM calls, embeddings, token charges or application dependencies.

```sh
npm ci --prefix tools/duplication --ignore-scripts
npm --prefix tools/duplication test
npm --prefix tools/duplication run check
```

The first measurement establishes the benchmark without arbitrary limits.
Subsequent checks use the policy and baseline from the PR's main-branch base
commit, with a fresh measurement of that same base. PRs must not edit the
inherited baseline; successful main CI alone commits tighter limits. Ordinary
application PRs use one authoritative comparison; tooling or policy changes get
targeted compatibility/migration validation. CI artifacts contain
metric deltas, both source locations and fragments for actionable refactoring.
See [the duplication tooling guide](tools/duplication/README.md) for baseline
bootstrap, trusted policy, report formats and required branch-rule setup.

## License

Codexometer is available under the [MIT License](LICENSE).
