---
name: chottag
description: Switch which Claude account Claude Code uses on this machine, with chottag (c-hottag). Use when the user wants to switch Claude accounts, change the serving or remote account, add or log in an account, check usage or limits across accounts, or fix a chottag install, or mentions chottag or hottag. Runs chottag with --json and never edits ~/.claude.
argument-hint: "[chottag command and arguments, e.g. tag B]"
allowed-tools: Bash(chottag status:*), Bash(chottag doctor --json), Bash(chottag update --check --json), Bash(chottag version:*), Bash(chottag tag:*), Bash(chottag next:*), Bash(chottag move:*), Bash(chottag remote:*), Bash(chottag rotate:*), Bash(chottag auto:*), Bash(chottag notify:*), Bash(chottag plan:*), Bash(chottag sessions:*), Bash(chottag names), Bash(chottag names --json)
---

# chottag: switch Claude accounts

chottag keeps several Claude accounts logged in side by side, each in its own
slot, and routes every Claude Code request through a local proxy that picks the
account. The user's own Claude Code login ("Home") is never changed.

The full reference, every command, flag, exit code, error code and JSON
field, is https://github.com/HaiNNT/c-hottag/blob/main/docs/commands.md.
This skill covers what a Claude Code session needs day to day.

## Words

- **Home**: `~/.claude` and `~/.claude.json`, the user's normal login. chottag
  never writes there, and neither do you.
- **account**: a login chottag keeps in `~/.chottag/accounts/<name>`.
- **serving**: the account that pays for inference now — the name after
  `serving:` on `chottag status`'s first line (`serving: X   remote: Y`).
- **remote**: the account that owns new claude.ai objects — the name after
  `remote:` on that same line: remote-control sessions, artifacts,
  connectors. Existing objects stay with the account that created them (a connector listed by several accounts goes to the pool's remote account when it listed it, unless `chottag own` pinned it).
  Routines are the exception: they always follow whichever account is
  remote.

`chottag status` then lists every account in a table with columns NAME, PLAN,
ORG, 5h, 7d and STATE (each 5h and 7d cell ends with `↻ <when>`, the next reset when known: time left under 5 h, else a clock time such as `23:59`, `Thu 08:00`, `Oct 9 18:00`; a reading older than its poll interval plus 15 min also shows its age and STATE `stale`, and `no reading` means never read), and ends with an `auto:` line: the mode, why it's
holding (if it is) and the last switch, e.g. `auto: balanced · holding A (5h
96%, resets in 9m) · last C→A 09:12 (limit)`, or `auto: off` when auto-switch
is off.

## With arguments

When invoked with arguments (`/chottag:chottag tag B`), run exactly:

```sh
chottag $ARGUMENTS --json
```

Then summarise the document for the user, as in "Reading results" below.
Without arguments, work out what the user wants and use "Common tasks".

## Rules

1. **Always pass `--json`** and decide from the document: `ok` is true on
   success; on failure branch on `error.code` (and `error.exit`), never on
   `error.message`, which is prose for humans. Relay every `warnings[]` entry.
2. **Log an account in with `chottag login <name> --json`**, run directly
   through Bash with `timeout: 600000` (the 10-minute maximum). It opens a
   browser and blocks until the user finishes there. Tell the user a browser
   window is waiting for them before you run it.
3. **Never run `/login` or `/logout` inside a Claude Code session.** They log
   Home in or out, not a chottag account. (`claude auth ...` and `claude
   setup-token` typed in a terminal skip chottag on their own; only a
   `/login` inside a session needs that session started with
   `CHOTTAG_BYPASS=1 claude`. On Claude Code 2.1.287 or newer the plugin's
   mod already stops both in a chottag session; see "The mod".)
4. **`tag` and `next` take effect from the session's next request.** They
   change the account for every Claude Code session started through chottag's
   `claude` shim (its `HTTPS_PROXY` names `127.0.0.1`), including this one if
   it was. A session started before chottag was installed is not routed.
5. **Never edit `~/.claude`, `~/.claude.json`, or anything in them**, and never
   edit the user's shell rc (`chottag setup` owns its PATH block). For a status
   line, show the snippet below and let the user apply it.
6. **Never run `chottag uninstall --purge` for the user.** It deletes every
   account's login and asks for a typed word in a terminal. Tell the user the
   command instead.
7. These refuse `--json` (they stream or run forever); don't run them for the
   user: `daemon logs`, `daemon run`, `proxy run`, `trace run|env|mark|summarize`
   (`summarize --all` prints the whole log),
   `help`. The daemon starts by itself when `claude` runs.
8. **Only read-only commands and everyday switches run without a permission
   prompt**: `status`, `doctor --json`, `update --check --json`, `version`,
   `tag`, `next`, `move`, `remote`, `rotate`, `auto`, `notify`, `plan`, `sessions`
   (it only reads) and `names` with no mode (`names --json` shows it). Setting
   a names mode (`names on|off`) asks first, as does everything
   else (`login`, `logout`, `doctor --fix`, `update`, `rename`, `uninstall`,
   `resume`, `stats`,
   `policy`, `pool add`, `pool join`, `pool leave`, `pool rm`)
   asks the user first. That is deliberate; don't work around it.

## Spreading sessions over accounts

By default every session uses the one serving account. `chottag policy spread`
places each new session on the account whose windows its sessions use up the
slowest (pace) and keeps it there, moving it only near a switch point, on a
limit, or when its prompt cache is already cold and another account is clearly
better. `chottag status` shows `policy: spread` (and `pin: <name>` if one is
pinned); its first line lists every account with live sessions, as in
`serving: A 5 · B 5   fallback: B`, and its decision names the account the
next session would get (`auto.next` in `status --json`). Offer it to a user
with several accounts who runs many sessions at once. Ask before running
`chottag policy spread`: it changes how every new session is placed. After
`chottag update`, run `chottag daemon restart` before turning spread on: an
older daemon ignores the policy and may reset it, and `chottag policy spread`
warns `daemon_predates_spread` when it finds one. Under it
`chottag next` is refused (`spread_next`); `chottag policy serial` goes back.
`pin: <name> (not a candidate now)` means the pinned account can't take new
sessions at the moment (limited, at a switch point, rotation off or needing a
login), so they are placed normally. `bad_policy` means a value other than
`serial` or `spread`. `chottag move <name>` puts one running session on a chosen
account (see the task table below).

## Pools

A pool is a named set of accounts with its own serving account, remote
account, policy and pin; the top-level fields are the `default` pool, and a
session picks its pool with `CHOTTAG_POOL=<name> claude`. `chottag pool --json`
lists them. `pool add`, `pool join`, `pool leave` and `pool rm` ask the user
first (not pre-approved). `chottag login <name> --pool <pool>` puts a new
account in that pool only (for an existing account it warns `pool_not_changed`; use
`pool join`). `tag <name>` and `remote <name>` act in the
account's pool; for an account in several, pass `--pool` (`pool_ambiguous`
otherwise). `next`, `tag --unpin`, `policy` and a bare `remote` take
`--pool` (default `default`). `rotate`, `plan`, `rename` and `logout` apply
in every pool.

**Before `pool join` that shares an account between pools, tell the user the
down-side** (the `shared_account` warning): the usage limit is shared, so the
pools affect each other. With a `spread` pool among them, their sessions
compete for the account, and heavy use in one pool moves the other's sessions
off it (their prompt caches go cold). With every pool on `serial`, if the
account serves both they use up its 5-hour window together and switch away
from it at the same time. Warn, then join only if the user still wants it.
When `login` says the email is already an account, `pool join` is the way to
use it in another pool. `update --version` below 0.8.0 is refused
(`pools_block_rollback`) while extra pools exist: `pool rm` them first (ask).
To remove a pool, take its members out (`pool leave`; an account in no other
pool needs `pool join <account> default` first), then `pool rm`.

Seeing them: `chottag status --json` has `pools[]` (each pool's `serving`,
`remote`, `policy`, `pin`, `accounts`, `liveSessions`, and the daemon's
`decision` and `lastSwitch`), `pools` and `shared` on each account, and a
`pool` on each session; they are there only while a pool other than
`default` exists (the top-level `serving`, `remote` and `auto` are
`default`'s). The text form adds a `POOLS` column and a line per pool, with
`(B shared with personal)` for a shared account. `chottag statusline` shows
`[work]` after the account for a session outside `default` (`pool` in
`--json`). Notices name the pool (`chottag: work: switched to C`).

**A pool that cannot serve fails closed.** With more than one pool, a request
its pool cannot serve (no serving account, every member out of rotation,
needs a login) is answered by chottag itself with a 503 naming the pool; it
never goes out on Home's own login, which could belong to another pool, and
the safety net's resend is off. An existing object whose owner needs a login
gets the 503 as well. Claude Code retries it, so a fix lands by
itself: `chottag pool` shows the members, then `chottag login`, `chottag
rotate <name> on` or `chottag pool join`. `chottag doctor` has the matching
warning: its `roles` row is `info` ("pool work has no account in rotation")
for such a pool. With only `default` an unservable serving request still passes
through as before.

**A remote or owner request never goes out on Home's login (0.8.5), with any
number of pools, when a remote account is set.** If the remote account (or the
object's owner) has no usable token after a 15-second wait for a refresh, chottag answers a 503, `chottag:
account A (remote) has no usable login right now; run: chottag login A`, and
the safety net never resends it on Home's login. The daemon keeps each pool's
remote account's token fresh (refreshed when 6 minutes or less are left).
The fix is `chottag login <name>`. After upgrading from before 0.8.5, run
`chottag daemon restart` and reconnect Remote Control once. Cost: an object
that only Home's login can see (made before chottag or by a `CHOTTAG_BYPASS=1`
session) now gets the remote account's 403/404; `chottag remote <account>` for
an account that can see it, or use it from a `CHOTTAG_BYPASS=1 claude` session.

Warnings to relay: `identity_suspect` (`adopt` found a slot whose email moved onto a serving account's with the org unchanged, and left the stored identity alone: run `chottag login <name>` for it), `shared_account` (above), `pool_not_changed` (`login
--pool` for an account that already exists), and `daemon_predates_pools`
(an error for `pool add`, a warning for `pool join`: the running daemon is
older than 0.8.0 or reports no version, so it cannot read a version 2
`state.json`; run `chottag daemon restart`, telling the user first, and repeat
the `pool add`). Once a pool exists the shim also refuses every session,
`default` included (exit 2), against such a daemon until it is restarted.

## If `chottag` is not found

- Installed, but this shell predates the install: use the full path,
  `"${CHOTTAG_HOME:-$HOME/.chottag}/bin/chottag"`, and tell the user to open a
  new shell. (Those calls are outside this skill's pre-approved commands, so
  they ask for permission.) If `CHOTTAG_HOME` was set at install time,
  `chottag setup` also recorded it in the same rc block as the PATH line, so a
  new shell resolves it without it needing to be set again by hand.
- Not installed: follow
  https://github.com/HaiNNT/c-hottag/blob/main/docs/for-claude-code.md,
  which installs without a clone and then adds this plugin.

## Common tasks

| the user wants | run |
|---|---|
| which account is serving, usage, limits | `chottag status --json` |
| which account is this session on, or what each live session uses | `chottag statusline --json` (`account`: this session's own account; `serving`: its pool's; `pool`: the pool, outside `default`; also `limited`, `lastSwitch` {`account`, `from`, `reason`}, `remote`, `remoteToken`, `fiveHourResetsAt`, `sevenDayResetsAt`, `nearWindow` and `noFiveHour` (the account has no 5-hour window: the card hides that bar), each left out when unknown); `chottag status --json` lists every live session in `sessions[]` |
| show in a status line whether this session goes through chottag | `chottag statusline [--cmux]` (prints only, no side effect; `--cmux` also sets the cmux sidebar pill; one line: `c» <this session's account> · 5h 42% · 7d 18% · ↻ 3h20m · 2/3 ok`, `↻` the time left to the next reset (`42m`, `3h20m`, `Mon 18:00`, `Oct 9 18:00`), with `[pool]` after the account outside `default`, `c» down` or `c» off`; never fails) |
| switch to a named account | `chottag tag <name> --json` |
| switch to the next account that is not limited | `chottag next --json` |
| spread sessions over accounts / pin new sessions | `chottag policy spread --json` (asks first: it changes how every new session is placed, and is not pre-approved); `chottag tag <name> --json` then pins new sessions to it (the pin is for new sessions only; on a rotation-off account it warns and is ignored); `chottag tag --unpin --json` clears the pin; `chottag policy serial --json` goes back to one serving account. Under spread `chottag next` is refused (`spread_next`) |
| move this session (or one named session) to an account, under spread | `chottag move <name> --json` from inside the session ("move this session to B"; `--session <sid>` from outside, a sid prefix of 4 or more characters from `chottag status --json`, `sessions[]`). The session switches at its next request and its prompt cache starts cold there, so say so. It is then *chosen*: only a limit, rotation off, a needs-login or login-refused state, its account going or leaving the session's pool, or a limit-hit retry moves it again. Refused (`move_refused`, exit 2, `error.reason`) when the account is out of rotation, needs a login, has its login refused or is limited; above a switch point only `--force` moves it. `move_serial` under serial, `no_session` outside a chottag session without `--session`, `session_ambiguous` for a prefix matching several. Warns `daemon_not_running` or `daemon_predates_move` (then `chottag daemon restart`) |
| pools: list, create, put an account in one, take it out, remove one | `chottag pool --json`; `chottag pool add <name> --json`, `chottag pool join <account> <pool> --json`, `chottag pool leave <account> <pool> --json`, `chottag pool rm <name> --json` (the last four ask first; explain the shared-account down-side above before a join that shares) |
| add or re-login an account | `chottag login <name> --json` (timeout 600000) |
| set the account that owns new remote-control sessions, artifacts, routines | `chottag remote <name> --json` |
| keep an account out of `next` | `chottag rotate <name> off --json` |
| rename an account | `chottag rename <old> <new> --json` |
| move one existing claude.ai object to another account, or see its owner | `chottag own <session\|environment\|artifact\|connector> <id> [account] --json` (asks first: it is not pre-approved) |
| register slots that already hold a login | `chottag adopt [--claude PATH] --json` (asks first); `chottag setup --label NAME` and `chottag login <name> --claude PATH` also take the real `claude`'s path (by default the real `claude` on PATH, never chottag's own shim) |
| several accounts show one email (legitimate when one login is in several orgs; before 0.8.3 a login, before 0.8.4 a refresh could also write the serving account's email into another account's slot; `doctor` lists them as an info `identities` row; `adopt` does not warn about a wrong email that was already recorded) | for the accounts that are wrong only: upgrade with `chottag update` (ask first), `chottag daemon restart` (tell the user first), then `chottag login <name>` for each affected account (the user does the browser step) |
| remove an account | `chottag logout <name> --json` (ask first; see below) |
| check or repair the install | `chottag doctor --json`, then `chottag doctor --fix --json` if the user agrees |
| the user lost their Claude Code sessions after a crash or quitting cmux | run `chottag sessions --json` first and show the user the list (`sessions[]`: `dir`, `pool`, `title` when it has one, `command`, or `missing: true` and no `command` when the conversation has no transcript; `unrecorded[]` lists conversations that were active before the loss but never recorded by chottag, each with its `command`, for the user to run by hand); then, if they agree, `chottag resume --json` relaunches them in their cmux tabs and directories, a session that was on Remote Control with `--remote-control='<title>'` so the Claude apps show its name (`placement` is `tab`, `new-tab`, `new-workspace`, `print`, `skipped` or `failed`; `unrecorded` is a count of those never-recorded conversations; `resume_failed` means some could not be, and they stay in the list; `resume_busy` means another resume is running). The list holds only sessions lost in the last 24 hours. `chottag resume --print --json` only prints the commands and marks nothing; `--pick` is for a human at a terminal. Both ask first: they are not pre-approved. `chottag sessions --all --json` lists every recorded session. `chottag name-session` is the plugin's own `UserPromptSubmit` hook, which names each session after its branch and Claude Code's generated title; never run it by hand, and `chottag names off` turns it off |
| session names (on, off; the old `model` was removed in 0.10.2 and fails) | `chottag names on --json` / `chottag names off --json`; `chottag names --json` shows it |
| a notice says an artifact's (or session's, connector's, environment's) owner is unknown | it is not route drift: the remote account could not open an object chottag has no owner for (for example one made outside chottag); other accounts were tried for reads. Usually do nothing. If the user knows which account owns it, `chottag own <kind> <id> <account> --json` (asks first: not pre-approved) |
| sessions say "Login expired", or a `chottag: Claude Code's own login was refused` notice, or the `home-login` doctor row, or `Home's login was refused since ...` in `status` | Claude Code's own (Home) login expired and could not refresh; chottag's accounts are fine. Tell the user to run `/login` in one Claude Code session (not something you can do for them); `status --json` `daemon.homeLoginRefused` is when it started |
| an account shows `login refused (403) since ...` in `status`, `loginRefused` / `loginRefusedStatus` on it in `status --json`, or a `token:NAME` doctor problem saying its login was refused | Anthropic refused that account's login on serving requests; chottag took it out of rotation (auto-switch, `next`, `move`, spread skip it) until it answers again (a 2xx on its own login, or the next successful usage poll (about every 30 minutes for an idle account; longer after the poll's own refusals back off)). Tell the user, and offer `chottag login NAME` (asks first: opens a browser) to clear it at once |
| the `plan-evidence` doctor row (info), or `noFiveHour` / `daemon.unknownLimitClaims` in `status --json` | evidence only, nothing acts on it: an account whose responses carry no 5-hour window (maybe a verified Ultra plan), or a refusal naming a limit chottag does not classify. Tell the user, and ask them to report the claim name |
| a "route drift" notice | a swapped request stayed refused after a retry, so the route table may not match this Claude Code version. A `chottag: a new route was refused` notice (or a daemon log line `... was refused as <account> (403); it may belong to the remote account`) is the same for a route the table does not list: tell the user it is counted, and offer to report it. The notice's next step is `chottag trace on` (asks first: not pre-approved) |
| desktop notifications | `chottag notify on --json` / `chottag notify off --json` |
| automatic switching near a limit (on by default) | `chottag auto --json`; `chottag auto off --json` / `chottag auto on --json` |
| auto-switch mode | `chottag auto mode balanced --json` or `chottag auto mode cache-optimize --json` |
| tell chottag an account's plan size (a `max?` plan on `status` means a Max account of unknown size: ask the user 5x or 20x/Ultra) | `chottag plan <name> ultra --json` (tiers: `pro`, `max5x`, `team`, `ultra`; Anthropic renamed Max 20x to Ultra, `max20x` is still accepted and `--json` keeps saying `max20x`; `--units N` overrides the tier's capacity per 1%, and a later `plan` without it clears the override; `chottag plan <name> --price N --json` sets the account's real monthly USD price for the usage stats comparison, `0` resets to the list price, and a later `plan` with a tier keeps it) |
| show what the user used and whether their plans fit (tokens and API-equivalent dollars per model and account, each account's value against its price and 7-day peak, how much of each week's credit went unused and what that cost (`avgUnusedPct`, `unusedUSD`), and keep/upgrade/downgrade/cancel verdicts) | `chottag stats --json` (`--by day` or `--by month`, `--since YYYY-MM-DD`, `--until YYYY-MM-DD`, `--account NAME`, `--weeks N`; `--html [--out PATH]` writes a self-contained report and prints its path; `--reimport` re-reads every transcript). It first imports Claude Code's transcripts (read-only) into `usage/` in the chottag home, which keeps numbers and model ids only. An unreadable transcript is skipped with a `usage_import_skipped` warning (a count, no path). Verdicts need N complete weeks of recorded utilization, so they start empty on a fresh install; the units behind them are chottag's estimate. Details: docs/stats.md |
| check for, or install, a newer chottag release | `chottag update --check --json`, then `chottag update --json` if the user agrees (`--repo OWNER/NAME` names another repo; `--check` reads GitHub directly) |

Accounts are named by name, email, or a unique name prefix.

## Updating

`chottag update --check` reports whether a newer release exists; `chottag
update` installs it, following the repo the user installed from, restarting
the daemon only if no Claude session is running (`--restart` restarts it
anyway); `chottag update --version vX.Y.Z` installs a specific release,
including an older one, to roll back. Before installing, `update` backs up
`state.json` into `~/.chottag/backups/` (`backups` in `--json`), and `setup`
backs up the shell rc file the same way before changing it. `update` keeps
the last three versions and verifies each download against the release's
checksums. `--no-restart` installs and leaves the daemon running.

The daemon also checks for a new release about every 6 hours (and `update --check` posts the one notice per version if it finds it first); `status` shows
`update: <v> available`, and `status --json` has `update` and `updates`, and `statusline --json` has
`updateAvailable` (the newer version, when there is one) and `restartPending`.
**Tell the user when one is available and offer `chottag update`.** The check
is on by default and can be turned off with `chottag update --auto-check off`.
`chottag update --auto-install on` lets the daemon install releases by itself
(same major version, at least 24 hours old). **Never turn auto-install on
unless the user says yes.**

When a newer chottag is installed but the daemon still runs the old one,
`status` says `daemon: running X, installed Y (restarts when idle, ...)`
(`daemon.restartPending` in `--json`, `⟳Y` on the status line). The daemon
restarts itself onto it once the proxy is idle (no request in flight, none in
the last 5 minutes); this is on by default and `chottag update --auto-restart
off` turns it off. To switch at once, run `chottag daemon restart`.

**After an update, the plugin.** `chottag update --json` (and `--check`, when a
newer release exists) returns `whatsNew` (the lead of each release you
skipped: `version`, `summary`, `url`) and `plugin` (`commands`, `note`).
Relay the summary to the user, then **ask whether to update this plugin too**:
chottag's update never touches it. On a yes, run `claude plugin marketplace
update c-hottag`, then `claude plugin update chottag@c-hottag`, and tell the
user to run `/reload-plugins` in their open sessions. Don't run them without
the yes. The mod also toasts, once per version, when the plugin is older than
chottag, and the card says `plugin X · chottag Y: update the plugin`.

**Finish the update.** When `chottag update --json` returns `"daemon":
"deferred"` with `"selfRestart": false` (the text says the running daemon
"can't restart itself" or "won't restart onto it"), the new version is not in
use yet and nothing will switch to it on its own. Tell the user, then run
`chottag daemon restart` to finish the update they asked for: it takes a few
seconds, and running sessions retry any request caught in the gap. With
`"selfRestart": true`, nothing more is needed.

If `chottag update` exits with `update_in_progress`, another update is
running (the user's, or the daemon's automatic install). Wait, then check
with `chottag update --check --json` or `chottag status --json`; don't retry
in a loop. Setting `CHOTTAG_NO_UPDATE_CHECK=1` in the daemon's environment
also switches the update check off.

## Reading results

- `status`: `daemon.liveSessions` counts the live sessions chottag launched.
  `lostSessions`, when present, is how many sessions were lost together at
  the last crash: offer the lost-sessions flow (`chottag sessions`, then
  `resume` if the user agrees).
  `serving` and `remote` are account NAMES that index `accounts[]`.
  Usage percentages are 0–100. An absent percentage means unknown: never show
  it as 0%. With `stale: true` the numbers are kept: show them with their age
  from `usage.updatedAt` (`45% (2h ago)`, as the text form does), never as
  live. `limited: true` means limited
  now, until `limitedUntil` when that is present. `token` is a state
  (`ok | expiring | stale | needs-login`); for `needs-login`, offer
  `chottag login <name>`. After a macOS logout or crash, a daemon left in
  the dead login session reports `stale`, not `needs-login`, and exits about
  a minute later; the next `claude` starts a fresh one, so do not offer
  `login` for that.
- `tag` / `next`: `serving` is the new account and `previous` the old one.
- `auto`: `enabled`, `mode`, `decision` (what the daemon is doing now) and
  `lastSwitch`. When a request hits a limit, chottag switches and resends it
  itself; `lastSwitch.retried` says whether that worked. Only when the notice
  says "Resend your last message" was the message refused, and it
  only needs resending: the next request goes to the new account.
- Failure codes and what to do:
  - `no_candidate` (exit 3): every other account is limited, needs a login,
    has its login refused, out of rotation, or genuinely full (100%). An account merely above its
    own switch point is picked anyway as a fallback — `serving` names it and
    `fallback` is `true` — so `no_candidate` means there was nothing left
    with any capacity at all, not just nothing below its switch point.
    `error.skipped` has each skipped one's reason (`limited | needs_login |
    login_refused | above_switch_point | out_of_rotation`) and reset time; tell the user.
    Only if they ask, `chottag next --force --json` switches anyway.
  - `unknown_account` / `ambiguous_account`: run `chottag status --json`, show
    the names, and ask which one.
  - `confirmation_required` (exit 3, from `logout`): ask the user; if they
    agree, run again with `--yes`.
  - `role_held` (exit 3): the account is serving or remote. Ask; `--force`
    moves the role to the next account first.
  - `login_failed`: the browser flow did not finish; offer to run it again.
  - `usage` (exit 2): the command line was wrong; fix it, don't retry blindly.
- `doctor`: each row has `id`, `status` (`ok | problem | info | fixed |
  skipped`), `detail` and `hint`. When every row is clean, the document is
  `ok: true` with the rows under `checks`. When one or more rows are a
  `problem`, the whole run is `ok: false`, exit 3, `error.code`
  `doctor_problems`, and the rows are under `error.checks` instead — look
  there, not at a top-level `checks`, to find them. Report the `problem` rows
  with their hints. `--fix` repairs only what is safe; the rest need the
  hinted command.

## The mod

On Claude Code 2.1.287 or newer this plugin also carries a mod (a view and a
guard; nothing depends on it). It draws a status card above the prompt
(the serving account and the one that would serve next, the remote account,
both usage windows with their resets, each bar showing whether use runs ahead
of the clock, how many accounts are ready), shows a toast when the session's account changes, an
update is out or the remote account needs a login, and adds the `/ct`
commands the user types themselves:

- `/ct`, `/ct status`: `chottag status`
- `/ct next`: `chottag next` (with `--pool P` in a session of pool `P`)
- `/ct tag NAME`: `chottag tag NAME` (with `--pool P` likewise)
- `/ct pool`: `chottag pool`
- `/ct names [on|off]`: `chottag names [on|off]`
- `/ct help`: the list

In a chottag session it also stops `/login` and `/logout`: "`/login` here would
change Claude Code's own login (your Home account), not a chottag account. To
add or repair a chottag account: `chottag login <name>` in a terminal. To
change Home anyway: start a session with `CHOTTAG_BYPASS=1 claude`, or run
`claude auth login` in a terminal." If the user sees that, point them at
`chottag login <name>`; don't try to get around it. The status line below is
only needed on an older Claude Code, or when the user also wants it there.

## Status line

chottag must not edit `~/.claude/settings.json`, and neither do you. chottag
never replaces the user's status line: `chottag statusline` gives their own
status line something to show. Ask first whether they already have one.

- **They have one (the usual case).** Add chottag's segment to what their
  script already prints. Show them the change and make it only with their
  yes. If their `statusLine` runs a command rather than a script, give them
  this script to save OUTSIDE `~/.chottag` (for example
  `~/.local/bin/chottag-statusline.sh`: `chottag uninstall --purge` deletes
  the whole `~/.chottag` tree), `chmod +x`, with their command in place of
  `YOUR_EXISTING_COMMAND`, and let them point `statusLine` at it:

  ```sh
  #!/bin/sh
  # Your status line, with chottag's segment added at the end.
  input=$(cat)                                        # Claude Code's JSON for this session
  line=$(printf '%s' "$input" | YOUR_EXISTING_COMMAND)
  seg=$(~/.chottag/bin/chottag statusline 2>/dev/null)
  printf '%s  %s\n' "$line" "$seg"
  ```

  To show only some of it, read fields instead:
  `chottag statusline --json | jq -r '.serving'` (fields: `session`,
  `daemon`, `serving`, `account`, `label`, `fiveHourPct`, `sevenDayPct`, `resetsAt`,
  `okAccounts`, `rotationAccounts`, `updateAvailable`, `restartPending`).
- **They have none.** Offer chottag's line on its own; they add this to
  `~/.claude/settings.json` by hand:

  ```json
  {"statusLine":{"type":"command","command":"~/.chottag/bin/chottag statusline"}}
  ```

The text line ends with ` · ↑<v>` when the update check found a newer
release `<v>`, and ` · ⟳<v>` when `<v>` is installed but the daemon still
runs the old one (it restarts itself when idle). The `off`, `down` and `up`
lines never show them.

`chottag statusline` only prints: it has no side effect. Offer the cmux
sidebar pill only to a user who runs cmux, and add `--cmux` to the command
(`seg=$(~/.chottag/bin/chottag statusline --cmux 2>/dev/null)`) only with
their yes.

Use `chottag statusline`, not `chottag status --json`, in a status line: it
knows whether this session goes through chottag, and it is built for every
redraw. It prints `c» off` rather than failing when chottag is gone, but
before `chottag uninstall --purge`, tell the user to take the segment (or
the `statusLine` entry) out.
