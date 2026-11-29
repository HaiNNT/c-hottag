# Command reference

Every `chottag` command, its flags and its `--json` output. `chottag help`
prints the command list; `chottag <command> --help` prints one command's
own lines (a command group like `daemon` or `trace` prints every one of its
verbs). An account is named by its display name, its email, or any prefix
of the name that matches exactly one account. Every path chottag reads or
writes is under `~/.chottag`, or under `$CHOTTAG_HOME` when that is set.
See [configuration](configuration.md) for the files under that tree, and
[auto-switch](auto-switch.md) for `chottag auto`'s settings.

## Global flags and help

| Flag | Meaning |
|---|---|
| `--json` | print one JSON document on stdout instead of the human text; accepted by every command except the ones below |
| `-h`, `--help` | print the command's usage and exit 0, without running it |

`chottag help` (also bare `chottag`, `chottag -h` and `chottag --help`)
prints the full command list.

These commands refuse `--json`, because they stream or run forever: `daemon
run`, `daemon logs`, `proxy run`, `trace run`, `trace env`, `trace mark`,
`trace summarize`, and `help` itself. Each fails with exit 2 and the error
code `json_unsupported` (`cli.go`'s `refuseJSON`).

## JSON output

Under `--json`, chottag writes exactly one JSON document to stdout and
nothing else there; every other line goes to stderr. Branch on `ok`, then
on `error.code` — never parse `error.message`, which is for humans and can
change. `warnings` is always an array, present even when empty, of
`{code, message}` objects: something worth knowing beyond the result. A
failing command's `error` object carries `code`, `message` and `exit`
(chottag's own process exit code), plus command-specific details, such as
`error.skipped` for `no_candidate` or `error.checks` and `error.problems`
for `doctor_problems`.

A success document:

```json
{
  "version": 1,
  "ok": true,
  "warnings": [
    {"code": "limited", "message": "B is limited until Sep 28 14:05"}
  ]
}
```

An error document:

```json
{
  "version": 1,
  "ok": false,
  "warnings": [],
  "error": {"code": "unknown_account", "message": "no account matches \"Z\"", "exit": 1}
}
```

## Exit codes

| Exit | Meaning |
|---|---|
| `0` | success |
| `1` | the command failed |
| `2` | a usage error: fix the command line |
| `3` | nothing failed, but you must decide something (confirm, pick an account, fix a doctor problem) |

## Install and update

### `chottag setup`

```sh
chottag setup [--claude PATH] [--label NAME] [--name DIR=NAME]...
```

Installs the shim: the `~/.chottag` tree, the local CA, the `bin/chottag`
and `bin/claude` symlinks, and a PATH line in your shell's rc file. It then
runs `chottag adopt` with the same arguments, so any slot that already
holds a login is registered without a fresh `claude auth login`.

Before `setup` changes a shell rc file that already exists, it copies it to
`~/.chottag/backups/` (named without the dot, e.g. `zshrc.20261002T150405Z`;
for a symlinked rc, the file it points to) and reports the path as
`rcBackup`. A new rc file, or one that needs no change, makes no backup, and
a failed backup stops `setup` before the rc is touched. The newest 5 backups
of each name are kept.

| Flag | Meaning |
|---|---|
| `--claude PATH` | path to the real `claude` binary, passed through to `adopt` (default: the real `claude` on PATH, never chottag's own shim) |
| `--label NAME` | label this install (1-16 characters of `a-z`, `0-9` and `-`; `""` clears it). It is stored as `label` in `state.json`, shows in `chottag status`, and turns notification titles into `chottag · NAME: ...`. A bare `setup` keeps the label. `scripts/dev-env` sets `dev` |
| `--name DIR=NAME` | register the slot dir `DIR` under the account name `NAME` (repeatable), passed through to `adopt` |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "installed": "/Users/alice/.chottag",
  "rcUpdated": true,
  "rcPath": "/Users/alice/.zshrc",
  "rcBackup": "/Users/alice/.chottag/backups/zshrc.20261002T150405Z",
  "adopt": {
    "adopted": [{"dir": "a", "name": "work"}],
    "updated": [{"dir": "b", "name": "personal"}],
    "skipped": [{"dir": "c", "reason": "no login"}]
  }
}
```

`adopt` is present, with empty arrays when there was nothing to adopt, and
absent when the inner adopt failed for another reason — that shows up
instead as an `adopt_failed` warning.

### `chottag adopt`

```sh
chottag adopt [--claude PATH] [--name DIR=NAME]...
```

Registers the account slot directories that already hold a login, so slots
created before chottag had a CLI are usable without logging in again.
chottag cannot import another tool's login into a slot (macOS ties a login
to its config directory path); this command only ever notices logins
already sitting in a slot chottag manages.

| Flag | Meaning |
|---|---|
| `--claude PATH` | path to the real `claude` binary, used to read each slot's login (default: the real `claude` on PATH, never chottag's own shim) |
| `--name DIR=NAME` | register the slot dir `DIR` under the account name `NAME` (repeatable) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "adopted": [{"dir": "a", "name": "work"}],
  "updated": [{"dir": "b", "name": "personal"}],
  "skipped": [{"dir": "c", "reason": "no login"}]
}
```

`adopt` refuses one shape of identity change, the one a slot damaged before
0.8.4 shows: the slot's email would change to the email of an account that is
serving (in any pool), and the stored organisation does not change (a blank
stored organisation, or a slot that reports none, counts as unchanged). Then the stored email and
organisation stay as they are, the account is not stamped as logged in, the
entry goes under `skipped` with the reason `identity_suspect`, and an
`identity_suspect` warning says to run `chottag login NAME` to repair it.
Everything else is adopted as usual: an unchanged identity that shares an email
(one login in several organisations), an email that moves together with the
organisation, an email that moves to one no serving account has (so an account
heals back to its true email even when a non-serving account shares it), a
first fill of a blank stored email, and a new slot. If the wrong email was
already recorded, `adopt` sees no change and does not warn: look at
`chottag status` and doctor's `identities` row (see
[troubleshooting](troubleshooting.md#an-account-shows-another-accounts-email)).

### `chottag update`

```sh
chottag update [--check] [--version V] [--repo OWNER/NAME] [--restart | --no-restart]
chottag update [--auto-check on|off] [--auto-install on|off] [--auto-restart on|off]
```

Installs the latest release from the repo chottag was installed from.
`--check` only reports whether a newer release exists; it installs
nothing, but, like the daemon's check, it posts the one desktop notice for a
newer version it is the first to find (see [Updating](updating.md#the-update-check)). It asks GitHub's API directly (one request, no `gh`, no token) and
also records the answer in `status.json`'s `update`, the same cache the
daemon's update check fills, only for the install's own repo and not for a
`--repo` that names another (see [Updating](updating.md#the-update-check)).

The whole install, from the download through `setup`, holds the update lock,
`run/update.lock`. A second `chottag update` at the same time exits `1` with
`update_in_progress` ("another chottag update is running"); nothing is
downloaded.

`--auto-check`, `--auto-install` and `--auto-restart` set a switch in
`state.json` and exit: they check and install nothing, and cannot be
combined with `--check`, `--version`, `--repo`, `--restart` or `--no-restart`
(exit `2`). They print `update check: on; auto-install: off; auto-restart:
on`, and with `--json`
`{"updates": {"check": true, "auto": false, "restart": true}}`. `--auto-install on` also turns
the check on; `--auto-check off` also turns auto-install off, since
auto-install needs the check, so `--auto-check off --auto-install on` is a
usage error (exit `2`). `--auto-restart on|off` is independent of the other
two: it lets the daemon restart itself, once idle, onto a newer chottag that
is installed but not yet running (on by default; see
[Updating](updating.md#restarting-onto-an-installed-update)).

Before anything is extracted or the new binary's `setup` runs (and after the
download is verified), `update` copies `state.json` to
`backups/state.json.<UTC stamp>` under `$CHOTTAG_HOME` (directory mode 0700,
file 0600; the newest 5 are kept) and prints a `backed up state.json to ...`
line. If that copy fails, nothing is installed and `update` fails with
`update_failed`; if only removing an old backup fails, it warns
`prune_failed`. `--check` and an already-up-to-date run make no backup.
`backups` in `--json` lists the `state.json` backup only; the rc backup that
the child `setup` makes is reported on stderr. This starts with updates run
by 0.6.0 or later: before the first update to 0.6.0, copy `state.json` by
hand (`cp ~/.chottag/state.json ~/.chottag/state.json.pre-v0.6.0`).

**What's new.** When a newer release exists (`--check`) or was just installed,
`update` ends with a `What's new:` block: for each release newer than the
version you were running, up to the one found or installed (at most 5, newest
first, drafts and prereleases skipped), its lead paragraph from the GitHub
release notes (cleaned of control characters, at most about 400 characters)
and the release URL. `--json` has the same as `whatsNew` (`version`,
`summary`, `url`). It comes from one more GitHub API request
(`releases?per_page=20`, through the same proxy and client as the check); if
that fails, the block is left out and the update or check goes on as usual.
The daemon's own automatic install (`--auto-install`) skips both blocks and
that request. The release link is kept only when it is a `github.com` page, and
the text is stripped of control, bidirectional and zero-width characters.

**The plugin step.** After such an install, and with `--check` when a newer
release exists, `update` also prints how to bring the Claude Code plugin to
the same release: `claude plugin marketplace update c-hottag`, `claude plugin
update chottag@c-hottag`, then `/reload-plugins` in each open Claude Code
session (`plugin` in `--json`: `commands` and `note`). chottag never runs
`claude` itself. The plugin's mod also notices a plugin older than chottag:
a toast once per version, and `plugin X · chottag Y: update the plugin` on
the card.

To undo an update: stop the daemon (`chottag daemon stop`), run `chottag
update --version vX.Y.Z` to put the older binary back, copy back the
`state.json` backup that the update being undone printed (it is also listed
in its `backups`; not the newest file, which the rollback itself just made),
then start the daemon (`chottag daemon start`).

| Flag | Meaning |
|---|---|
| `--check` | report whether a newer release exists; install nothing |
| `--version V` | install this release tag instead of the latest, e.g. to roll back. Below 0.8.0 it is refused (`pools_block_rollback`) while pools beyond `default` exist |
| `--repo OWNER/NAME` | use this repo instead of `install.json`'s or the default |
| `--restart` | restart the daemon even if a claude session is running |
| `--no-restart` | install, but leave the daemon running (`daemon` is `not-restarted`); the daemon uses the new version after `chottag daemon restart`, or restarts itself when idle (unless `--auto-restart off`; daemons from 0.6.0 on). Not with `--restart` |
| `--auto-check on\|off` | turn the daemon's update check on or off; sets the switch and exits |
| `--auto-install on\|off` | let the daemon install a new release by itself (opt-in, see [Updating](updating.md#automatic-install)); sets the switch and exits |
| `--auto-restart on\|off` | let the daemon restart itself, when idle, onto an installed newer version (on by default, see [Updating](updating.md#restarting-onto-an-installed-update)); sets the switch and exits |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "repo": "HaiNNT/c-hottag",
  "current": "v0.3.0",
  "latest": "v0.4.0",
  "updateAvailable": true,
  "installed": true,
  "pruned": ["v0.2.0"],
  "backups": ["/Users/alice/.chottag/backups/state.json.20261002T150405Z"],
  "daemon": "deferred",
  "liveSessions": 2,
  "selfRestart": false,
  "whatsNew": [
    {"version": "0.4.0", "summary": "A one-paragraph lead from the release notes.", "url": "https://github.com/HaiNNT/c-hottag/releases/tag/v0.4.0"}
  ],
  "plugin": {
    "commands": ["claude plugin marketplace update c-hottag", "claude plugin update chottag@c-hottag", "/reload-plugins"],
    "note": "chottag does not run claude. Run the first two in a terminal, or have Claude Code run them after you agree, then /reload-plugins in each open Claude Code session."
  }
}
```

`whatsNew` and `plugin` are there when a newer release exists (`--check`) or
was installed, and left out otherwise (a rollback, an up-to-date install).

`daemon` says what happened to the daemon after an install: `restarted`,
`restart-failed`, `deferred` (a session is running: the daemon restarts
itself once idle, unless `--auto-restart off`, or run `chottag daemon restart`
yourself), `not-running`, `not-probed` (the daemon could not be
asked), or `not-restarted` (`--no-restart`). It is left out when nothing was
installed. With `deferred`, `selfRestart` says whether the running daemon
restarts itself onto the new version when idle; `false` (a daemon from before
0.6.0, auto-restart off, or a daemon newer than what was installed) means the
update finishes only with `chottag daemon restart`, and the text says so:
`the running daemon (0.5.0) can't restart itself: run chottag daemon restart
once when convenient`.

### `chottag uninstall`

```sh
chottag uninstall [--purge]
```

Removes the shim: the fenced PATH block in your shell's rc file, the
`bin/chottag` and `bin/claude` symlinks, and `ca/bundle.pem`. It leaves the
CA itself and every account's login in place, so a plain `uninstall` alone
can never destroy a login. `backups/` (copies of `state.json` and your rc
file, which can hold secrets you export in it) stays too, unless you use
`--purge`.

`--purge` additionally deletes the whole `$CHOTTAG_HOME` tree — every
login included — but only after you type the word `purge` at a prompt;
anything else aborts with no change. Because that prompt cannot be
scripted, `--purge` refuses `--json`: it fails with
`confirmation_required`, exit 3.

| Flag | Meaning |
|---|---|
| `--purge` | also delete every account slot's login (irreversible; requires typed confirmation; refuses `--json`) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "removed": ["bin/chottag", "bin/claude"],
  "purged": false
}
```

### `chottag version`

```sh
chottag version
```

Prints chottag's own version. It takes no flags.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "chottag": "v0.4.0"
}
```

## Accounts

### `chottag login`

```sh
chottag login NAME [--pool POOL] [--claude PATH]
```

Logs a slot in through the browser (`claude auth login`) and registers it
under `NAME`. Running it again for an existing account re-logs in that
same slot.

A new account joins `POOL` only, or `default` without `--pool`; never every
pool. An account that already exists keeps its pools: if `--pool` names a pool it
is not in, `login` warns `pool_not_changed` (`<name> is already registered;
--pool applies only to a new account. To add it to <pool>, run: chottag pool
join <name> <pool>`). An unknown pool is exit 2, `no_pool`, before the
browser opens. When the email is already registered under another name,
`login` warns `email_registered`. If there is a pool that account is not in
(`--pool`, else the first extra pool), it says `<email> is already account b;
to use it in another pool, run: chottag pool join b <pool>`, which shares the
one login instead of logging it in twice; otherwise it keeps its older text. See [`chottag pool`](#chottag-pool).

| Flag | Meaning |
|---|---|
| `--pool POOL` | the pool a new account joins (default: `default`) |
| `--claude PATH` | path to the real `claude` binary (default: the real `claude` on PATH, never chottag's own shim) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "account": "work",
  "email": "alice@example.com",
  "org": "Acme"
}
```

### `chottag logout`

```sh
chottag logout NAME [--claude PATH] [--force] [--yes]
```

Revokes a slot's login and removes the account. `--force` is required when
the account is currently serving or remote in any pool; it moves each such
role to another member of that pool first (or to none), then continues.
Its memberships in every pool go with it.

| Flag | Meaning |
|---|---|
| `--claude PATH` | path to the real `claude` binary (default: the real `claude` on PATH, never chottag's own shim) |
| `--force` | log out even if the account is serving or remote (moves the role first) |
| `--yes` | do not ask for confirmation |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "account": "work",
  "removed": true,
  "dir": "a",
  "movedServing": "personal",
  "movedRemote": "personal",
  "movedInPools": [
    {"pool": "work", "serving": "team", "remote": "team"}
  ]
}
```

`movedInPools` lists the roles handed off in pools other than `default`, and
is absent when there were none.

### `chottag rename`

```sh
chottag rename OLD NEW
```

Renames an account (its display name only): the slot directory and its
Keychain login stay exactly as they are. `rename` takes no flags; running
it again with the same arguments resumes an interrupted rename. A running
session's Remote Control stays on the renamed account: the daemon's record of
which account answers the session follows the slot, not the name.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "from": "work",
  "to": "acme-work",
  "roles": ["serving"],
  "ownerEntries": 3,
  "resumed": false,
  "changed": true
}
```

### `chottag plan`

```sh
chottag plan NAME TIER [--units N] [--price N]
chottag plan NAME --price N
```

Sets `NAME`'s plan tier for auto-switch: `pro`, `max5x`, `team` or `ultra`
(Anthropic renamed Max 20x to Ultra: `max20x` is still accepted, and
`--json` and `state.json` keep saying `max20x`). `--units` overrides the tier's own capacity units per 1%; without
it the tier's default applies (pro 1, max5x 5, ultra 20, team 5), so
re-running `plan` without `--units` also clears an earlier override.

`--price` sets the monthly price in USD that the usage stats compare the account's usage against; `0` resets it to the plan's list price (pro 20, max5x 100, ultra 200; team has none). `chottag plan NAME --price N` changes only the price and keeps the tier and units, and a later `chottag plan NAME TIER` keeps a price you set.

| Flag | Meaning |
|---|---|
| `--units N` | capacity units per 1%, 1-1000 (default: the tier's own) |
| `--price N` | monthly price in USD, 0-100000; `0` resets to the list price (default: keep what is set) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "account": "work",
  "plan": "max5x",
  "units": 5,
  "price": 100,
  "priceSource": "list"
}
```

`price` is the effective monthly price: the `--price` override, else the tier's list price, else `null`. `priceSource` says which: `set`, `list` or `none`.

### `chottag rotate`

```sh
chottag rotate NAME [on|off]
```

Includes or excludes `NAME` from `chottag next` and auto-switch's
rotation. With no verb it only prints the current setting. It takes no
flags: a stray flag is exit 2, never treated as `NAME` or `on`/`off`.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "account": "work",
  "rotate": true,
  "inRotation": 2
}
```

## Switching

### `chottag tag`

```sh
chottag tag [NAME] [--force] [--pool POOL]
chottag tag --unpin [--pool POOL]
```

Sets the serving account: the one whose login the proxy hands to Claude
Code. With no `NAME` it moves to the next account in rotation, the same
choice `chottag next` makes. `--force` switches even past a limit, a
switch point, a needs-login state or a login-refused mark — but never past
rotation (a rotated-out account is never picked).

Under [`chottag policy spread`](#chottag-policy), `tag NAME` also pins new
sessions to `NAME` and prints a line saying so (`pin` in `--json`). If
`NAME` has rotation off the pin is stored but not used while its rotation is
off, and the line says that. A bare `tag` is refused under spread, as
`next` is (`spread_next`). `tag --unpin` clears the pin; it takes no `NAME`
and no `--force`, and under `serial` it is a usage error, because a pin has
no effect there. Under `serial`, `tag` never touches the pin.

With [pools](#chottag-pool), `tag NAME` acts in `NAME`'s pool when it is in
exactly one. When `NAME` is in several, `--pool POOL` is required
(`pool_ambiguous` without it), and `POOL` must be one of its pools
(`not_in_pool`). A bare `tag` and `tag --unpin` act in `--pool` (default:
`default`), and spread is judged per pool. An unknown pool is `no_pool`. A
result outside `default` says `serving: NAME (pool POOL)`.

| Flag | Meaning |
|---|---|
| `--force` | switch even past a limit, a switch point, a needs-login state or a login-refused mark (never past rotation) |
| `--unpin` | under spread, clear the pin (no `NAME`) |
| `--pool POOL` | the pool to act in (default: `NAME`'s pool, or `default`) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "serving": "work",
  "previous": "personal",
  "pin": "work",
  "pool": "work"
}
```

`pin` appears only under spread; `tag --unpin` answers with `serving` only.
`pool` is present only outside `default`.

### `chottag move`

```sh
chottag move NAME [--session SID] [--force]
```

Under [`chottag policy spread`](#chottag-policy), puts one running session on
`NAME`. Its next inference request goes out as `NAME`, and it stays there: a
session you moved is *chosen*, and only a hard trigger (its account is limited,
has rotation off, needs a login, has its login refused, is gone or left the pool) or a limit-hit
retry moves it off. A switch point or the cold-cache rebalance does not. The
command only writes a request into `state.json`; the daemon applies it once, at
the session's next request. A request already in flight finishes on the old
account, and the prompt cache starts cold on `NAME`.

Without `--session` it moves the session it runs in (found as `chottag
statusline` finds it), so `! chottag move B` works at a session's prompt, and
so does asking Claude Code in that session to move it to B. With `--session SID`
it moves a live session whose sid starts with `SID` (at least 4 characters; the
sid `chottag status --json` lists under `sessions`). `NAME` is resolved like
`tag NAME`, and must be in the session's pool (`not_in_pool`).

`NAME` is refused (`move_refused`, exit 2, with the reason in the message and
as `reason` in `--json`) when it is out of rotation, needs a login, has its
login refused, or is limited, even with `--force`; and when it is above a switch point, unless
`--force`. Under `serial` there is nothing to move (`move_serial`: use
`chottag policy spread`, or `chottag tag NAME` to move every session). A
session that is already on `NAME` exits 0 with a line saying so, and becomes
chosen; the refusal is checked first, so a session already on `NAME` is still
refused when `NAME` cannot take it (a switch point passes with `--force`).
Writing the request also drops requests of sessions that have ended.

If no daemon runs, the command succeeds with the warning `daemon_not_running`
(the move applies when one starts and the session next makes a request). A
daemon older than 0.10.10 ignores moves: the warning `daemon_predates_move`
says to run `chottag daemon restart`.

| Flag | Meaning |
|---|---|
| `--session SID` | the session to move: a sid prefix of at least 4 characters (default: the session this runs in) |
| `--force` | move even to an account above its switch point (never past rotation, a login or a limit) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "session": "8cda02c0d5e44f6a9b1c2d3e4f5a6b7c",
  "account": "B",
  "from": "A",
  "pool": "work"
}
```

`from` is the account the daemon last placed the session on (`""` when
unknown). `pool` is present only outside `default`. In a `move_refused` error
`reason` is the autoswitch reason text (`out of rotation`, `needs login`,
`login refused`,
`limited`, `above switch point`).

### `chottag next`

```sh
chottag next [--force] [--pool POOL]
```

Moves the serving account to the next one in rotation, within the pool
(`--pool`, default `default`; unknown is `no_pool`). Under
[`chottag policy spread`](#chottag-policy) it is refused with exit 2 and code
`spread_next`: sessions sit on different accounts, so a machine-wide "next"
has no meaning (in that pool: another pool on `serial` still moves). Use
`chottag tag NAME` to pin new sessions, or `chottag policy serial` to go back
to one serving account.

| Flag | Meaning |
|---|---|
| `--force` | switch even past a limit, a switch point, a needs-login state or a login-refused mark (never past rotation) |
| `--pool POOL` | the pool whose serving account moves (default: `default`) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "serving": "work",
  "previous": "personal",
  "skipped": [
    {"name": "team", "reason": "limited", "until": "2026-09-28T14:05:00Z"}
  ],
  "fallback": false,
  "pool": "work"
}
```

`pool` is present only outside `default`.

### `chottag remote`

```sh
chottag remote [NAME] [--pool POOL]
```

Sets, or with no `NAME` shows, the account that owns claude.ai objects
(Remote Control sessions, environments, artifacts and connectors created
from here on) for a pool. Also `chottag rc` and `chottag remote-control`.
`remote NAME` acts in `NAME`'s pool when it is in exactly one; in several it
needs `--pool` (`pool_ambiguous`), and the pool must be one of its
(`not_in_pool`). A bare `remote` shows `--pool`'s remote (default: `default`;
unknown is `no_pool`). Its only flag is `--pool`; any other is exit 2.

| Flag | Meaning |
|---|---|
| `--pool POOL` | the pool to act in (default: `NAME`'s pool, or `default`) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "remote": "work",
  "changed": true,
  "pool": "work"
}
```

`pool` is present only outside `default`.

### `chottag own`

```sh
chottag own KIND ID [ACCOUNT]
```

Re-attributes one already-created claude.ai object to `ACCOUNT`, or with no
`ACCOUNT` prints its current owner. `KIND` is one of `session`,
`environment`, `artifact` or `connector`. It takes no flags.

A connector may be listed by several accounts. The query form then also
prints `listed by:` those accounts (`listers` in the JSON); a call goes to
the session pool's remote account when it listed the id, else to the printed
owner. Setting an `ACCOUNT` on a connector pins it: the pin wins over the
remote account.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "kind": "session",
  "id": "s_123",
  "account": "work",
  "reassigned": true,
  "listers": ["work", "home"]
}
```

`listers` appears only in the query form for a connector: the accounts that
listed the id.

## Status and health

### `chottag status`

```sh
chottag status
```

Prints each account's usage and limit state: which is serving, which is
remote, each account's 5-hour and 7-day utilization, and whether the
daemon is currently passing requests through on Home's login instead of
the account you chose. Also `chottag ls`. It takes no flags. With more than
one pool it adds a `POOLS` column and a line per pool (see below).

A cell shows its reading's age (`45% (2h ago)`) only when the reading is
older than the account's poll interval plus 15 minutes: 45 minutes for a
rotating account, 2 hours 15 minutes for a rotation-off one (the daemon polls
an idle account about every 30 minutes, the remote and other rotation-off
accounts every 2 hours). A younger reading shows the plain number, so an
age points to an account the poll cannot reach (`needs-login`, or a poll that
keeps failing). A window that has reset since an old reading shows
`unknown (reset since)`. `unknown` means chottag has never read the account's
usage. An account whose responses carry no 5-hour window (`noFiveHour` in
`--json`) shows `none` in the 5h column. In `--json` an account whose reading is older than 10 minutes, or never read, has
`stale: true` and the reading's time in `usage.updatedAt`; that contract does
not change.

`STATE` is `ok` when the account is not limited, not passing through and its
reading is within that window, `stale` when the reading is older (its cells
show the age), and `no reading` when chottag has never read the account's
usage. `limited ...` and `passthrough: ...` take precedence. `login refused
(403) since 15:04` (or 401) takes precedence over all of them: see below.

`loginRefused` (RFC 3339, left out when none) is when the daemon first saw
Anthropic refuse this account's own login with a 401 or 403 on serving
requests, after the token was refreshed and the request retried;
`loginRefusedStatus` is that status. An account so marked is out of rotation:
auto-switch, `chottag next`, `chottag move` and the status line's `next` skip it
(reason `login refused`), spread placement does not pick it, a session on it
leaves it, and under `serial` a serving account that is marked is switched off
(trigger `refused`) when auto is on. `chottag next --force` and `chottag tag
NAME` still work. The mark clears on its own when the account answers again
(any 2xx on its own login, or the next successful usage poll (about every 30 minutes for an idle account; longer after the poll's own refusals back off)), or when you run `chottag login NAME`, the immediate fix; a
token renewal does not clear it. It is kept across daemon restarts, and a
login newer than the mark hides it at read time. `chottag doctor`'s
`token:NAME` row reports it as a problem.

Each 5h and 7d cell ends with `↻` and the window's next reset when it is
known and still ahead. Under 5 hours it is the time left (`<1m`, `42m`,
`2h41m`, `3h` on the hour); beyond that it is a clock time in your local
time: `23:59` later the same day, `Thu 08:00` within 6 days, `Oct 9 18:00`
after that: `28% ↻ 3h20m`, `99% (16h ago) ↻ Fri 18:00`. The status line keeps
its compact time-left form. A cell that is `unknown`, or whose reset time is
unknown or already past, has no `↻`. `--json` already carries the times as
`fiveHourResetsAt` and `sevenDayResetsAt`.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "accounts": [
    {
      "name": "work",
      "email": "alice@example.com",
      "org": "Acme",
      "usage": {
        "fiveHourPct": 42.5,
        "sevenDayPct": 10,
        "fiveHourResetsAt": "2026-09-28T19:00:00Z",
        "sevenDayResetsAt": "2026-10-03T00:00:00Z",
        "updatedAt": "2026-09-28T14:00:00Z",
        "source": "observed"
      },
      "limited": false,
      "limitedUntil": "2026-09-28T19:00:00Z",
      "window": "5h",
      "reason": "",
      "token": "ok",
      "tokenAt": "2026-09-01T00:00:00Z",
      "loginRefused": "2026-09-28T13:58:12Z",
      "loginRefusedStatus": 403,
      "rotate": true,
      "passthrough": "",
      "plan": "max5x",
      "pools": ["default", "personal"],
      "shared": true,
      "stale": false,
      "noFiveHour": true,
      "pace": {"ratio": 1.4, "burn5h": 320}
    }
  ],
  "serving": "work",
  "remote": "work",
  "label": "dev",
  "limits": {
    "allLimited": false,
    "nextReset": "2026-09-28T19:00:00Z",
    "nextResetAccount": "work"
  },
  "daemon": {
    "running": true,
    "port": 47821,
    "heartbeat": "2026-09-28T14:00:30Z",
    "routeDrift": 0,
    "routeDriftUnclassified": 0,
    "lastDrift": {"method": "POST", "path": "/api/frame/{id}", "account": "work", "at": "2026-09-28T13:59:41Z"},
    "unknownLimitClaims": [{"claim": "seven_day_fable", "count": 2, "lastSeen": "2026-09-28T13:50:00Z"}],
    "homeLoginRefused": "2026-09-28T13:58:12Z",
    "zeroIdExtractions": 0,
    "ownerWriteDrops": 0,
    "notifyErrors": 0,
    "liveSessions": 1,
    "restartPending": "0.6.0",
    "version": "v0.4.0",
    "versionMismatch": false,
    "identity": "verified"
  },
  "trace": {
    "lastTraced": {"claudeVersion": "2.1.282", "at": "2026-09-20T00:00:00Z"}
  },
  "sessions": [
    {
      "pid": 4242,
      "started": "2026-09-28T13:50:00Z",
      "sid": "3f9c1a2b",
      "pool": "default",
      "account": "work",
      "lastSeen": "2026-09-28T14:00:10Z",
      "requests": 17,
      "conversations": 1,
      "chosen": true
    }
  ],
  "auto": {
    "mode": "balanced",
    "decision": "holding work (5h 42%, resets in 5h)",
    "next": "work",
    "lastSwitch": {
      "from": "personal",
      "to": "work",
      "trigger": "threshold",
      "window": "5h",
      "pct": 90,
      "at": "2026-09-28T09:00:00Z",
      "retried": true
    },
    "userChosen": false,
    "burnRate": 12.5,
    "pools": {
      "personal": {
        "decision": "holding work (5h 42%, resets in 5h)",
        "next": "work",
        "lastSwitch": {
          "from": "dev",
          "to": "work",
          "trigger": "threshold",
          "window": "5h",
          "pct": 90,
          "at": "2026-09-28T10:00:00Z",
          "retried": false
        },
        "userChosen": false
      }
    }
  },
  "update": {
    "latest": "0.5.0",
    "publishedAt": "2026-09-30T09:00:00Z",
    "checkedAt": "2026-10-01T09:00:00Z",
    "available": true,
    "notified": "0.5.0",
    "error": "",
    "auto": {
      "version": "0.5.0",
      "at": "2026-10-01T09:00:00Z",
      "ok": false,
      "error": "refused"
    }
  },
  "updates": {
    "check": true,
    "auto": false,
    "restart": true
  },
  "policy": "spread",
  "pin": "work",
  "servingAccounts": [{"name": "work", "sessions": 1, "chosen": 1}],
  "names": "on",
  "lostSessions": 2,
  "pools": [
    {
      "name": "default",
      "serving": "work",
      "remote": "work",
      "policy": "spread",
      "pin": "work",
      "accounts": ["work"],
      "liveSessions": 1,
      "servingAccounts": [{"name": "work", "sessions": 1, "chosen": 1}],
      "decision": "holding work (5h 42%, resets in 5h)",
      "lastSwitch": {
        "from": "personal",
        "to": "work",
        "trigger": "threshold",
        "window": "5h",
        "pct": 90,
        "at": "2026-09-28T09:00:00Z",
        "retried": true
      }
    },
    {
      "name": "personal",
      "serving": "work",
      "remote": "dev",
      "policy": "spread",
      "pin": "dev",
      "accounts": ["dev", "work"],
      "liveSessions": 0,
      "servingAccounts": [{"name": "dev", "sessions": 1, "chosen": 1}],
      "decision": "holding work (5h 42%, resets in 5h)",
      "lastSwitch": {
        "from": "dev",
        "to": "work",
        "trigger": "threshold",
        "window": "5h",
        "pct": 90,
        "at": "2026-09-28T10:00:00Z",
        "retried": false
      }
    }
  ]
}
```

**Pools.** `pools`, an account's `pools` and `shared`, and `auto.pools` are
present only while the install has more than one pool (see [`chottag
pool`](#chottag-pool)); with only `default` the document is exactly what it
was. The top-level `serving`, `remote`, `policy`, `pin` and `auto` (its
`decision` and `lastSwitch`) are the `default` pool's, in place. `pools[]` has
one entry per pool, `default` first and the rest sorted: its `serving`,
`remote`, `policy`, `pin` (under spread), member `accounts`, `liveSessions`
(sessions placed in the pool; an unidentified session counts for `default`),
and the daemon's `decision` and `lastSwitch` for it. `auto.pools` is the same
two fields, and `userChosen`, for each pool other than `default`. An account's `pools`
lists the pools it is in, and `shared` is `true` when that is more than one:
they then share its usage limit. A session's `pool` (in `sessions`) says which
pool it runs in.

**Spread display.** Under `spread` the first line of the text form lists every
account that carries a live session, with its count, in registration order,
then the fallback and the remote account:

```text
serving: A 5 · B 5   fallback: B   remote: C
```

`fallback` is the `serving` field (the account for unidentified sessions and
for when no account can take a session), and `none` stands in for the list
with no live session. A session counts on the account the daemon placed it on,
else the account it last used; a session you moved shows `B 1 (1 chosen)`. The
separate `live sessions:` line is dropped under spread, as its counts moved
into this one; under `serial` the first line and that line are unchanged. A
spread pool's line after the table has the same shape for that pool (`pool
personal · serving A 2 · B 1 · fallback B · remote C · spread · ...`). In
`--json`, `servingAccounts` is the same list as `{"name", "sessions"}` entries:
at the top level for a spread `default` pool, and in the entry of each spread
pool in `pools[]`. It is left out under `serial`, and `[]` with no live
session. An entry also has `chosen`, the number of its sessions placed there
with `chottag move`, when there is one. Each account that is a candidate
under spread has `pace`: `ratio` is the score a new session would see (at most
3) and `burn5h` the account's measured 5-hour burn in units per hour (a whole number: a percentage point of a window times the plan units, so an Ultra (`max20x`) 5-hour window is 2000).
`auto.next` (and the `next` of each pool in `auto.pools`) is the account the
next new session would get, `""` when none could take it, and left out under
`serial`. `auto.burnRate` is the serial burn (units per active hour) whenever any pool is
serial; only when every pool is spread is it the sum of the `default` pool's members' 5-hour
pace burn. The decision names the same pick and why (see [`chottag
auto`](#chottag-auto)).

`names` is always present (`on`, `model` or `off`); the text form prints a
`names:` line only when it is not `on`.

`lostSessions` is how many sessions were lost together at the last crash or
cmux quit and wait for [`chottag resume`](#chottag-resume); it is omitted when
there are none, and the text form prints one line for it (`2 sessions were lost
at 18:01: chottag resume`).

The text form adds a `POOLS` column after `NAME` (`personal,work`), and
after the table one line per pool:

```text
pool work · serving A · remote A · serial · 3 live sessions · holding A (5h 40%, resets in 2h) · last B→A 09:12 (limit) (B shared with personal)
```

The decision and the last switch follow the `auto:` line's rules (the decision
only while the daemon runs and auto-switch is on). A spread pool shows `spread`
and its pin. An account in more than one pool is flagged at the end of each of
its pools' lines: `(B shared with personal)`. The header's `serving` and
`remote` are the `default` pool's, and say `none` when it has no
members.

`policy` and `pin` show how new sessions are placed (see [`chottag
policy`](#chottag-policy)). `policy` is `"spread"` and is left out under
`serial`, so a serial document is exactly what it was before; `pin` is the
account `chottag tag NAME` pinned, left out when none is set or the policy is
`serial`. The text form adds a line after `auto:` only under spread:
`policy: spread`, or `policy: spread · pin: work`, and `(not a candidate now)`
after the pin when that account cannot take a session at this moment (rotation
off, needs a login, has its login refused, limited, or at a switch point). Under `serial` the text
form has no such line.

`update` is the daemon's release-check cache. It is left out until a check
has run (the daemon's, or `chottag update --check`). `latest` is the newest
release seen, `available` is whether it is newer than the version that ran the check (the daemon, or `update --check`), `notified`
is the version a notification was last sent for, `error` is the last check's
failure, and `auto` is the last auto-install attempt. `updates` is the two
switches from `state.json`, always present: `check` (the daemon's update check),
`auto` (its automatic install) and `restart` (its restart when idle); see [`chottag update`](#chottag-update).

The text form adds one line, `update: 0.6.0 available (run: chottag update)`,
only when the cache says a release newer than this build is available.

`noFiveHour` (per account, absent when false) and `daemon.unknownLimitClaims`
(absent when empty) are evidence only; nothing acts on them. `noFiveHour` is
set when an account's responses carry unified rate-limit headers with a 7-day
window but no 5-hour window (a verified Ultra account may have none), and
cleared by a response with a 5-hour window. `unknownLimitClaims` lists, for
at most 8 distinct names (first seen kept), the binding limit claim of a
rejected refusal that chottag does not classify (anything but the 5-hour and
7-day windows, such as a separate weekly limit), with `count` and `lastSeen`;
such a refusal is still not treated as a limit. The daemon log gets one line
the first time each is seen per account or name. `chottag doctor` shows both
in its `plan-evidence` row. Both are kept in the status cache across daemon
restarts, so the row stays until the evidence is gone: `noFiveHour` until a
5-hour window is seen again, `unknownLimitClaims` until the status cache is
removed.

`daemon.lastDrift` names the latest request counted in `daemon.routeDrift`:
`method`, `path` (the route-table template, such as `/api/frame/{id}`, never a
raw path, a query or an id), `account` and `at`. Metadata only. It is absent
until a drift is counted, and it stays (like the counter) when the daemon stops;
`chottag doctor`'s `route-drift` row repeats it. A 401 on a request whose token
came late (a refresh for that account was running when the request asked for
it, or the token was only expiring) is not counted as drift: the trace record
is marked `lateToken` and the daemon log has a line saying so.

`daemon.homeLoginRefused` is when Claude Code's own (Home) login started being
refused: the first 401 of an open episode, on a request that went out on that
login (not swapped, or resent on it by the safety net). A 2xx on that login
closes the episode and the field is left out, as it is when the daemon is not
running. While it is set the text form prints `Home's login was refused since
15:45: run /login in a Claude Code session`. Once the episode is 30 seconds
old the daemon sends one desktop notice (`chottag: Claude Code's own login was
refused`, at most once an hour) and `chottag doctor` shows a `home-login`
problem; the daemon log has a line when the episode starts and one when it
ends.

`daemon.restartPending` is the installed version the running daemon is not
yet using: the version `bin/chottag` resolves to under `versions/`, or, if it
does not, `install.json`'s `version` (the daemon then shows it but never
restarts itself onto it, since the restart would run `bin/chottag`), when it
is newer than the daemon's own. The daemon stamps it every minute; it is left out when nothing
is pending or the daemon is not running. The text form then prints `daemon:
running 0.6.0, installed 0.6.1 (restarts when idle, or run: chottag daemon
restart)`, or, with `--auto-restart off`, `(run: chottag daemon restart)`. The
daemon restarts itself only from 0.6.0 on: an older daemon never stamps
`restartPending`, so after an update from 0.5.x it needs one manual
`chottag daemon restart`.

`label` is the install's label (`chottag setup --label`); it is omitted when
none is set, and the text form shows it as `(NAME)` on the first line.

`accounts[].dir` (the account's slot directory) is never shown: `status`
clears it from every account before reporting.

`daemon.liveSessions` counts the `claude` sessions chottag launched that are
still alive, from the same session registry `daemon stop` reads. The text
form prints it as `live sessions: N` next to the daemon lines, with the
count per account when there are any: `live sessions: 3 (A 2, B 1)`. Accounts
come in name order; a session with no account yet, and an old shim's
unidentified one, count under `–`. It is `0` when none is alive, and is
present whenever a daemon object is reported or a session is alive.

`sessions` lists the same live sessions, one per `claude` chottag launched
that is still alive, ordered by `started`. It is left out when none is alive.

- `pid` and `started` are always there.
- `sid` is the first 8 characters of the session's id, enough to tell
  sessions apart and no more; `pool` is `default`. Both are left out for a
  session an older shim started, which chottag cannot identify.
- `account` is the account the session's last inference request used. It is
  left out until the session has made one.
- `lastSeen`, `requests` and `conversations` come from the daemon's activity
  record for the session: when it last made any request, how many requests
  chottag routed for it (each account choice counts, so a 429 retry counts
  twice), and how many times its conversation changed. They are left out
  until the daemon has seen the session.
- `chosen` is `true` when the session was put on its account with
  [`chottag move`](#chottag-move) and has not been moved off by a hard trigger
  since; it is left out otherwise. The text form's live-sessions line marks
  these: `live sessions: 3 (A 2, B 1 (1 chosen))`.

### `chottag stats`

```sh
chottag stats [--by day|month] [--since YYYY-MM-DD] [--until YYYY-MM-DD]
              [--account NAME] [--weeks N] [--json] [--html [--out PATH]] [--reimport]
```

Prints how much you used Claude Code, from chottag's usage ledger and Claude
Code's own transcripts: tokens and API-equivalent dollars overall, per model
and per account; each account's value against its plan price and its 7-day
peak; and a verdict per account and for the whole set of accounts (keep,
upgrade, downgrade, cancel). Every figure, threshold and caveat is explained
in [Usage stats](stats.md).

Before it reads, `stats` imports the transcripts it has not seen (each
account slot's `projects/` folder, and Home's `~/.claude/projects`, opened
read-only) into `usage/` in the chottag home, and rolls raw events older than
90 days into daily totals. The first run imports all history; later runs only
what is new. The daemon does the same once at start and every 24 hours.

| Flag | Meaning |
|---|---|
| `--by day\|month` | the time series: `month` (default) or `day`; without it, a `--since` within 31 days of the end of the period gives `day` |
| `--since YYYY-MM-DD` | first day of the period (default: the first day of the month five months ago; with `--by day`, 30 days ago) |
| `--until YYYY-MM-DD` | last day of the period, inclusive (default: today) |
| `--account NAME` | only this account's row and verdict; NAME is a name, email or unique prefix, or an account that is only in the ledger now; no match is exit 1 `unknown_account` |
| `--weeks N` | complete 7-day windows behind each verdict, 1-52 (default 4) |
| `--html` | write a self-contained HTML report to `usage/report.html` in the chottag home and print its path |
| `--out PATH` | with `--html`: write the report to `PATH` instead |
| `--reimport` | read every transcript again, ignoring what was imported before |

Dates are in the machine's local time zone. A bad flag value, a `--since` in the future, `--out`
without `--html`, or an `--until` before `--since` is exit 2.

A transcript file or folder that cannot be read is skipped, counted and tried
again next time: `stats` reports the rest and warns `usage_import_skipped`
(on stderr in text mode, in `warnings` with `--json`), with the count and no
path. If the import fails outright (the ledger cannot be written, say),
`stats` still reports from the ledger as it stands and exits 0, with a warning
(`usage_import_failed`) that names the kind of failure, never a path. If another process (the daemon's
daily import) holds the ledger, `stats` says so on stderr and waits.

With `--json`, stdout is one document: the report's members below, plus
`html` (the written path) when `--html` was given. `--html` without `--json`
prints the path only.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "since": "2026-11-01T00:00:00+07:00",
  "until": "2026-11-26T12:00:00+07:00",
  "by": "month",
  "total": {"in": 2200, "out": 420000, "cr": 10200000, "cw5m": 0, "cw1h": 36000, "web": 0, "total": 10658200, "usd": 43.6, "usdUnknown": false, "estimated": false},
  "byModel": {"claude-opus-5-5": {"in": 2200, "out": 420000, "cr": 10200000, "cw5m": 0, "cw1h": 36000, "web": 0, "total": 10658200, "usd": 43.6, "usdUnknown": false, "estimated": false}},
  "unattributed": {"in": 100, "out": 10000, "cr": 400000, "cw5m": 0, "cw1h": 0, "web": 0, "total": 410100, "usd": 1.9, "usdUnknown": false, "estimated": false},
  "periods": [{"key": "2026-11", "tok": {"in": 2200, "out": 420000, "cr": 10200000, "cw5m": 0, "cw1h": 36000, "web": 0, "total": 10658200, "usd": 43.6, "usdUnknown": false, "estimated": false}, "byModel": {"claude-opus-5-5": {"in": 2200, "out": 420000, "cr": 10200000, "cw5m": 0, "cw1h": 36000, "web": 0, "total": 10658200, "usd": 43.6, "usdUnknown": false, "estimated": false}}}],
  "accounts": [
    {
      "name": "B", "tier": "max20x", "units": 20, "price": 200, "priceSource": "list",
      "tok": {"in": 2100, "out": 410000, "cr": 9800000, "cw5m": 0, "cw1h": 36000, "web": 0, "total": 10248100, "usd": 41.7, "usdUnknown": false, "estimated": false}, "valueRatio": 0.25, "avgPeak": 78, "usdPerPct": 0.54, "usdPerUnitPct": 0.027, "from": "2026-11-01", "avgUnusedPct": 22, "unusedUSD": 10.12,
      "weeks": [{"reset": "2026-11-20T09:00:00+07:00", "peakPct": 78, "limited": false, "units": 20, "usd": 42.1, "usdPerPct": 0.54, "unusedPct": 22, "unusedUSD": 10.12, "inferred": false}]
    }
  ],
  "verdicts": [{"account": "B", "kind": "keep", "text": "Keep. Weekly peak averaged 78% over 4 windows, limited in 0; peak demand 15.6 of 20 units. On average 22% of each week's credit went unused ($40.94 over 4 windows).", "basis": {"avgPeak": 78, "avgUnusedPct": 22}}],
  "overall": {"payUSD": 200, "units": 20, "peakDemand": 15.6, "suggest": {"max20x": 1}, "suggestUSD": 200, "changes": [], "kind": "keep", "text": "You pay $200/mo for 20 units; ..."},
  "thresholds": {"windows": 4, "upgradeAvgPeak": 90, "headroom": 1.15},
  "notes": ["Units are chottag's capacity model, not Anthropic's published numbers; ..."],
  "html": "/Users/alice/.chottag/usage/report.html"
}
```

`html` appears only with `--html`. `until` is the end of the period: the
start of the day after `--until`, or now when no `--until` was given;
`from` (an account's) is the first day its price is pro-rated over, the later
of `since` and the account's first day in the ledger; `usdPerUnitPct` is
`usdPerPct` divided by `units` (what 1% of a Pro costs; `null` when
`usdPerPct` is); `byModel` and `periods[].byModel` are
keyed by model id, each value shaped like `total`. `tier` is the stored tier name (`max20x` for Ultra). `price` and
`valueRatio` are `null` when the account has no price (a team plan, or no
tier); `avgPeak`, `usdPerPct` and `avgUnusedPct` are `null` without a
complete 7-day window to average. A window's `unusedPct` is 100 minus its
`peakPct` (at least 0), and its `unusedUSD` that share of a week of the plan
price; an account's `unusedUSD` sums its windows', and both are `null`
without a price. `inferred` marks a window chottag counted as 0% used: it
watched the account that week but no reset was reported, because nothing
was used. A verdict's `kind` is `keep`, `upgrade`, `downgrade`, `cancel`,
`insufficient` or `none`. `usdUnknown` and `estimated` mark a total that
includes a model with no list price, or one priced as its family's newest.

### `chottag statusline`

```sh
chottag statusline [--json] [--cmux]
```

Prints one line for Claude Code's status line: whether the Claude Code
session that runs it goes through chottag, which account this session uses,
its usage, its next reset and the pool's health. It never reads stdin, and
always exits `0` (a bad argument is still exit `2`). It prints nothing
secret: no token, email, path or proxy secret.

| Flag | Meaning |
|---|---|
| `--cmux` | also set the cmux sidebar pill (see below); off by default |

`--json` (global) prints the fields instead of the line.

It is meant to be **consumed by your own status line**, not to replace it:
add its line to what your status-line script already prints, or read its
fields from `--json`. It needs nothing from stdin, so a script can call it
as it is:

```sh
#!/bin/sh
# Your status line, with chottag's segment added at the end.
input=$(cat)                                        # Claude Code's JSON for this session
line=$(printf '%s' "$input" | YOUR_EXISTING_COMMAND)
seg=$(~/.chottag/bin/chottag statusline 2>/dev/null)
printf '%s  %s\n' "$line" "$seg"
```

Point `statusLine` at `chottag statusline` itself only when you have no
status line of your own. Prefer it over `chottag status --json` in a status
line: it knows whether the session running it goes through chottag, which
`status --json` (the global view) does not, and it is built to run on every
redraw.

A session counts as routed when either holds: one of its first 8 ancestor
processes is a live `claude` session chottag launched, or `HTTPS_PROXY` is
`http://chottag...@127.0.0.1:<port>` for this home's port (a user of
`chottag` or `chottag.<pool>.<sid>`). Then the daemon is asked, for at most
300 ms, whether it answers.

The session is found first by `HTTPS_PROXY`: its user name, `chottag.<pool>.<sid>`
(`chottag.default.<sid>` outside a pool), gives the session id and pool. Only the user name is read; the password is never
read into anything it prints. Without one, the ancestor walk's registry
entry names the session. The account shown is that session's own, once the
daemon has seen it make an inference request. Before that, for a session
chottag cannot identify, and for the legacy `chottag:<secret>` credential, it
is the serving account. It never changes anything.

| Line | Meaning |
|---|---|
| `c» work · 5h 42% · 7d 18% · ↻ 3h20m · 2/3 ok` | routed, the daemon answers; `work` is the account this session uses |
| `c» C [work] · 5h 42% · …` | the same for a session in the pool `work` (`CHOTTAG_POOL=work`): `[work]` follows the account, only outside `default` |
| `c» up` | routed, the daemon answers, but no account is serving |
| `c» down` | routed, but the daemon does not answer |
| `c» off` | not routed, chottag is not set up, or anything went wrong |

With an install label (`chottag setup --label dev`), the label follows the
mark in every state: `c» dev off`, `c» dev · work · 5h 3% · …`.

- `5h NN%` and `7d NN%` are this session's account's usage, rounded; an unknown
  or stale value prints `–`. For an account with no 5-hour window (`noFiveHour`
  in `--json`) the `5h` part is left out and only `7d NN%` shows.
- `↻ 3h20m` is its next reset, as time left: the 5 h reset when the 5 h use is
  at or above 80 %, otherwise the earlier of the two known resets. It reads
  `↻ 42m` under an hour (rounded down; `↻ <1m` under a minute), `↻ 3h20m`
  under a day (`↻ 3h` on the hour), `↻ Mon 18:00` within 6 days and
  `↻ Oct 9 18:00` beyond that, in local time. Left out when unknown.
- `n/m ok` is the accounts in rotation that are not limited, out of all
  accounts in rotation, counted in this session's pool. Left out when none is
  in rotation.
- `↑0.6.0` is last, only when the update check found a newer release
  (`chottag update` installs it). It takes no colour, and the `off`, `down`
  and `up` lines never show it. The cmux pill carries it too.
- The figures come from the status cache the daemon keeps; the statusline
  asks the daemon nothing beyond the health probe.
- Colour: the mark and the label are bold blue (amber with a label); a
  limited serving account turns `5h` and `7d` red. Colour is on although
  stdout is not a terminal, because Claude Code renders it; `NO_COLOR`
  turns it off.

The cmux sidebar pill is only set with `--cmux`; a bare `chottag statusline`
has no side effect: it only prints, never calls cmux, and never touches
`run/`. With `--cmux`, and only when `CMUX_WORKSPACE_ID` is set, it also
sets a pill named `chottag` for that workspace, holding the same line
without colour, when the line changed since the last one sent (remembered in
`run/pill-<workspace>.txt`). The cmux call is bounded to 300 ms and its
failure is ignored. `--cmux` combines with `--json`.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "session": "routed",
  "daemon": "up",
  "serving": "work",
  "pool": "work",
  "account": "work",
  "label": "dev",
  "fiveHourPct": 41.6,
  "sevenDayPct": 18.2,
  "resetsAt": "2026-10-01T19:00:00+07:00",
  "okAccounts": 2,
  "rotationAccounts": 3,
  "updateAvailable": "0.6.0",
  "restartPending": "0.6.0",
  "fiveHourResetsAt": "2026-10-01T19:00:00+07:00",
  "sevenDayResetsAt": "2026-10-03T14:00:00+07:00",
  "nearWindow": "5h",
  "noFiveHour": true,
  "limited": true,
  "lastSwitch": {
    "account": "work",
    "from": "other",
    "reason": "limit",
    "at": "2026-10-01T11:59:00+07:00"
  },
  "remote": "other",
  "remoteToken": "needs-login",
  "next": "other"
}
```

`session` is `routed` or `home`. `daemon` is `up`, `down` or `unknown`
(`unknown` when the session is not routed: the daemon is not asked).
`serving` is empty unless the session is routed and the daemon is up.
`account` is the account this session uses (see above), present when
`serving` is; `serving` is the serving account of the session's pool.
`pool` is that pool, present only outside `default` (and only for an
identified session whose pool still exists).
`label`, `fiveHourPct`, `sevenDayPct`, `resetsAt` (RFC 3339), `okAccounts`
and `rotationAccounts` are left out when unknown. `updateAvailable` is the
release the update check found (newer than this build), and is left out
otherwise. `restartPending` is the installed version the daemon is not yet
running (`daemon.restartPending` in `status`); the text form shows it as
` · ⟳0.6.1` after the update suffix. Both are shown only while the session is
routed and the daemon is up.

The last nine fields feed the [Claude Code mod](#claude-code-mod)'s card and
notices, and are left out when unknown. `fiveHourResetsAt` and
`sevenDayResetsAt` (RFC 3339, local) are the two windows' own resets, each
left out once it is past; `resetsAt` stays the one the text line shows.
`nearWindow` is `5h` or `7d`: the window whose use is closer to the account's
switch point (the card draws it bold). `noFiveHour` is `true`, and otherwise
left out, when the account's responses carry no 5-hour window (the same mark as
`status --json`'s `noFiveHour`): the card then leaves out its 5-hour segment and
the status line's `5h` part in the compact form. A 5-hour figure that is merely
unknown still shows as `-`. `limited` is `true` while the
session's account is limited. `lastSwitch` is the session's pool's last
auto-switch: the account it moved to (`account`), the one it left (`from`),
why (`reason`, `limit`, `threshold` or `refused`) and when (`at`, RFC 3339).
`remote` is the pool's remote account (`""` when it has none, left out when not known), and `remoteToken` its token state when
that is `stale` or `needs-login`. `next` is the account that would serve the
pool next: the one auto-switch would move to on a limit, or the one
`chottag next` would pick while auto-switch is off. It is `""` when no
account could take over. Under `spread` it is the pick the daemon published
for the pool's next new session (`auto.next`, or the pool's `next`), `""` when
that daemon has none. It is left out when the
running daemon is older than 0.10.10 or its version cannot
be ordered, so an old daemon right after an update does not read as "none".

### `chottag doctor`

```sh
chottag doctor [--fix]
```

Checks the install and, under `--fix`, repairs what it can safely repair.
Prints one line per check, then an indented `→ hint` line for a problem it
did not fix. Exits `0` when nothing is a problem, `3` when one remains
(`doctor_problems`, still under `--json`), and `1` for an internal error
(an unreadable `state.json`, or a check that panicked).

| Flag | Meaning |
|---|---|
| `--fix` | repair what doctor can repair safely |

Its checks, in the order they run:

| Check | What it checks | What fixes it |
|---|---|---|
| `setup` | chottag is set up in this home at all (gates every later check) | `chottag setup` |
| `tree` | every directory the tree needs exists | `--fix` creates the missing ones |
| `ca` | the local CA (`ca/ca.pem`, `ca/ca.key`) exists, loads and is safe | `--fix` creates a missing pair, or fixes an owned key's permissions, while no daemon runs |
| `proxy-secret` | `ca/proxy.secret` exists, is 0600 and well formed | `--fix` regenerates a missing or unusable one, while no daemon runs |
| `bin` | `bin/chottag` and `bin/claude` point at this binary | `--fix` relinks them, unless one already points at another working chottag |
| `rc-block` | your shell's rc file has the chottag PATH block | `--fix` writes it, copying the existing file to `backups/` first and printing the path on stderr |
| `path` | this process's PATH already finds `claude` in `bin/` | open a new shell |
| `roles` | the serving and remote roles name a registered account, in every pool: a pool's roles name one of its own members, and a pool with members has both | `--fix` gives a dangling role to the first registered account, and a dangling serving role to the first account in rotation (the row names the targets). In a pool other than `default` it uses that pool's members only, and leaves serving empty when none is in rotation |
| `identities` | accounts that share an email are listed as `info` (expected when one login is in several orgs; before 0.8.4 a background refresh could also write the serving account's email into another account's slot). Never a problem | `chottag login NAME` for an account whose email is wrong |
| `real-claude` | the cached real `claude` path is still what PATH resolves | `--fix` re-resolves and re-caches it |
| `port` | the daemon's port answers, or is free | `--fix` moves state.json to a free port (only with no daemon and no live sessions) |
| `daemon` | a daemon that holds `daemon.lock` also answers on its port | `chottag daemon restart` |
| `daemon-version` | a running daemon's health version matches this chottag binary | `chottag daemon restart` |
| `daemon-identity` | a running daemon proved it holds this install's proxy secret | `chottag daemon restart` |
| `token:NAME` | the daemon's last recorded token state for the account; a problem when the daemon recorded the account's login refused (403) on serving requests (out of rotation until it answers again) | `chottag login NAME` |
| `owners` | every `owners.json` entry names a registered account | `chottag own <kind> <id> <account>`, or re-run `chottag rename` |
| `route-drift` | the running daemon saw a swapped request about a claude.ai object, to a route the table does not list, or answered 404 (except on `POST /v1/messages`), refused after a refresh and retry (resent on Home's login, or, for a remote, owner or pooled request, refused as is); a refused route on a serving account's fallback is settled later, up to 10 minutes: when the account is shown to work (a request on a listed serving route, such as `/v1/messages`, answered 2xx on its own login) it is counted, and when the account is marked login refused it is not (it is the account's login, not the route); a request for an object whose owner chottag does not know is not counted (it gets its own notice, `chottag: an artifact's owner is unknown`, at most once an hour per account); a 401 or 403 on `/v1/messages` or `POST /api/oauth/validate` is not counted; the detail ends with the last counted request (`the last was POST /api/frame/{id} as work at Sep 28 13:59:41`, metadata only; `status --json` `daemon.lastDrift`); a 401 on a request whose token came late (a refresh was running when it asked for the token, or the token was only expiring) is a slow refresh and is not counted; when some of the count was a route the table does not list refused 403 (or 401 `permission_error`), which may belong to the remote account, the detail says how many (`status --json` `daemon.routeDriftUnclassified`, absent when 0) and the daemon log has one line per method and path an hour | `chottag trace on` |
| `home-login` | Claude Code's own login (Home's) is not being refused: a problem while the running daemon has an open episode, at least 30 seconds old, of requests that went out on that login (not swapped, or resent on it) and were answered 401, since Claude Code then says `Login expired` in every session although chottag's accounts are fine (`status --json` `daemon.homeLoginRefused`, the episode's start, absent when none; a 2xx on that login closes it); info when no daemon has reported | run `/login` in a Claude Code session |
| `limits` | whether every account is currently limited | wait for a reset |
| `version-drift` | the installed Claude Code version has been traced | `chottag trace on` |
| `plan-unknown` | every account has a known plan tier | `chottag plan NAME TIER` |
| `plan-evidence` | present only when chottag has recorded an account whose responses carry no 5-hour window (`status --json` `noFiveHour`) or a refusal whose binding limit claim it does not classify (`daemon.unknownLimitClaims`); always info, never a problem; please report the claim name | none |
| `usage-ledger` | `usage/` in the chottag home is writable and has had a transcript import; info (never a problem) when it is read-only or nothing was imported yet. It reads modes and times only, never a ledger line | `chottag stats` imports the history |

With more than one pool, the `roles` row names each pool (`default: serving
A, remote A; work: serving B, remote B`) and flags a problem as `work serving
"X"`. A pool whose members are all out of rotation is a warning, not a
problem: the row is `info`, says `warning: pool work has no account in
rotation, so its sessions get a 503`, and hints `chottag rotate NAME on`.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "checks": [
    {
      "id": "version-drift",
      "status": "ok",
      "detail": "Claude Code 2.1.282 was traced on Sep 20 00:00",
      "hint": "",
      "installed": "2.1.282",
      "lastTraced": {"claudeVersion": "2.1.282", "at": "2026-09-20T00:00:00Z"}
    }
  ],
  "problems": 0
}
```

With one or more problems left, `doctor` fails instead: `ok: false`, exit
`3`, `error.code` is `doctor_problems`, and the same `checks` (every row,
including the ok ones) and `problems` (the problem count) travel under
`error`:

```json
{
  "version": 1,
  "ok": false,
  "warnings": [],
  "error": {
    "code": "doctor_problems",
    "message": "1 problem(s)",
    "exit": 3,
    "checks": [
      {
        "id": "bin",
        "status": "problem",
        "detail": "bin/chottag does not point at /Users/alice/.chottag/bin/chottag",
        "hint": "chottag doctor --fix",
        "installed": "",
        "lastTraced": {"claudeVersion": "2.1.282", "at": "2026-09-20T00:00:00Z"}
      }
    ],
    "problems": 1
  }
}
```

### `chottag names`

```sh
chottag names [on|off]
```

Shows or sets session naming (see [`chottag name-session`](#chottag-name-session)).
`on`, the default, names a session after its branch, then Claude Code's title.
`off` names nothing. `names model`, from 0.10.1, was removed in 0.10.2 and
exits 2 without changing anything; a saved `model` reads as `on`. With no value it prints the
mode, in one line (`names: on (branch, then Claude's title)`). It is stored in
`state.json` and read on each prompt, so a change needs no restart. `chottag
status` shows a `names:` line when the mode is not `on`. A bad value exits 2.
`CHOTTAG_NAME_SESSIONS` overrides it when set; see
[`chottag name-session`](#chottag-name-session).

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "names": "model"
}
```

### `chottag notify`

```sh
chottag notify [on|off]
```

Shows or sets the desktop-notification switch (macOS; on by default). With
no verb it only prints the current setting. It takes no flags.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "notify": true
}
```

### `chottag policy`

```sh
chottag policy [serial|spread] [--pool POOL]
```

Shows or sets how new sessions are placed. `serial`, the default, is one
serving account for every session. `spread` places each new session on the
account whose windows its sessions use up the slowest (pace; see [how it
works](how-it-works.md#spreading-sessions-spread)) and keeps it there. With no value it prints the
policy, and the pin under `spread` (`pin: NAME`). Its only flag is
`--pool`: each pool has its own policy (default: `default`; unknown is
`no_pool`), and a result outside `default` says `policy: spread (pool work)`.
Any other value is exit 2, code `bad_policy`. Switching policy changes nothing
about rotation, and keeps a stored pin (which has no effect under `serial`).
See [`chottag tag`](#chottag-tag) for pinning.

| Flag | Meaning |
|---|---|
| `--pool POOL` | the pool whose policy to show or set (default: `default`) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "policy": "spread",
  "pin": "work",
  "pool": "work"
}
```

`pin` is always present, `""` when unset or when the policy is `serial`.
`pool` is present only outside `default`.

Setting `spread` on a pool that has an account shared with another pool adds
a `shared_account` warning for each such account (see
[`chottag pool`](#chottag-pool)).

When the running daemon is older than this `chottag` (or its version cannot
be ordered), turning spread on adds the warning `daemon_predates_spread`:
a daemon from before 0.7.0 ignores the policy and, the next time it writes
`state.json`, drops it. Run `chottag daemon restart` first, then the policy
takes effect. The warning does not refuse the change, and `tag NAME` under
spread gives it too. No daemon, or one at the same or a newer version, gives
none.

## Sessions

After cmux quits or the Mac crashes, every open Claude Code session dies. The
shim writes one journal entry per session it launches (under
`$CHOTTAG_HOME/sessions/`), the daemon records each session's Claude Code id
and when it ended, and these two commands read it. Only sessions launched
through chottag's `claude` shim are known. The guide is [Getting sessions back
after a crash](resume.md). `chottag sessions` and `chottag
resume` end the entries whose process is gone themselves, so neither needs the
daemon.

The *lost batch* is the set of sessions that died together at the last crash
or cmux quit: they ended with their shell (not by `/exit`), within two minutes
of the newest one, are not already running again, and have been seen sending a
request (so there is a Claude Code id to resume), one per id. Only a session
that ended within the last 24 hours counts for the default batch of `sessions`
and `resume` and for the `status` hint (an older loss is most likely a tab you
closed on purpose); `sessions --all` lists everything. A session that started
before the machine last booted is always treated as lost, since its process id
may belong to another process now.

### `chottag sessions`

```sh
chottag sessions [--all] [--json]
```

Lists the lost batch (sessions lost in the last 24 hours), each with the command `chottag resume` would run. With
`--all` it lists every recorded session instead, newest first: its `STATE` is
`running`, `exited` (it ended with its shell alive), `lost` or `resumed`. It
takes no arguments.

| Flag | Meaning |
|---|---|
| `--all` | every recorded session, not only the lost batch |

```text
DIR                    POOL      STATE   ENDED             TITLE           COMMAND
/Users/alice/acme-api  default   lost    2026-10-06 18:01  Fix Acme login  cd '/Users/alice/acme-api' && claude --resume 1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed
/Users/alice/acme-web  -         unrecorded  2026-10-06 17:58  Add Acme search  cd '/Users/alice/acme-web' && claude --resume 6f1c2a90-3d4e-4b7a-8c15-9e0d2b7a41f3
```

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "sessions": [
    {
      "pid": 4242,
      "dir": "/Users/alice/acme-api",
      "pool": "default",
      "native": "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
      "started": "2026-10-06T16:10:00Z",
      "ended": "2026-10-06T18:01:00Z",
      "outcome": "lost",
      "resumed": "2026-10-06T18:05:00Z",
      "cmuxWorkspace": "E72B0882-62C2-44E3-9566-AAFA22CE3974",
      "cmuxSurface": "E983EC5D-2601-4C14-894B-05EDB2CC3ADD",
      "command": "cd '/Users/alice/acme-api' && claude --resume 1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
      "title": "Fix Acme login",
      "missing": true
    }
  ],
  "unrecorded": [
    {
      "dir": "/Users/alice/acme-web",
      "native": "6f1c2a90-3d4e-4b7a-8c15-9e0d2b7a41f3",
      "modified": "2026-10-06T17:58:00Z",
      "title": "Add Acme search",
      "command": "cd '/Users/alice/acme-web' && claude --resume 6f1c2a90-3d4e-4b7a-8c15-9e0d2b7a41f3"
    }
  ]
}
```

The example shows every field at once (the docs tests require it): a row has `resumed` only after it was resumed (then `--all` only, and it has no `command`). `sessions` is `[]` when there is nothing to list (the text form says `no lost
sessions`). `pool`, `native`, `ended`, `outcome`, `resumed`, `cmuxWorkspace` and
`cmuxSurface` are omitted when unknown (a running session has no `ended`). The
`command` is set only for the sessions in the lost batch (also under `--all`).
A lost session whose conversation has no transcript (Claude Code deleted it, or
it never wrote one) has `missing: true` and no `command`: there is nothing to
resume, and `chottag resume` skips it.

`unrecorded` lists conversations that were active shortly before the batch was
lost but that chottag never recorded (a session an old shim launched): a
transcript under `projects/*/` last written within 2 hours before the batch's
newest end (and no more than 2 minutes after) that no journal entry names, with
an absolute `cwd` in its first 64 KiB. Newest first, at most 50; `[]` when
there is no lost batch or none qualifies. In the text form they follow the
batch with the state `unrecorded` and the time of their last write. `chottag
resume` never places them. `dir` is the conversation's `cwd`, `modified` its
last write, `title` as below (omitted when empty).

`title` (and the `TITLE` column, `-` when empty) is the session's name in Claude
Code, read live from its transcript and never stored: the last `custom-title`
(a `/rename`, or the name `chottag name-session` set) if there is one, else the
last `ai-title` (the title Claude Code generates after the first prompt). It
is omitted when the transcript has neither or cannot be found. chottag reads
only those two record types, under `CLAUDE_CONFIG_DIR` or `~/.claude`. Control
characters are stripped.

### `chottag resume`

```sh
chottag resume [--pick] [--print] [--json]
```

Relaunches the lost batch, each session in its own directory and pool
(`cd '<dir>' && claude --resume <id>`, with `CHOTTAG_POOL=<pool>` before
`claude` outside `default`). A session whose transcript shows it was on
Remote Control, and that has a title, gets `--remote-control='<title>'` at
the end, so Remote Control lists it under its name and not as
`<host>-<words>` (see [known limitations](known-limitations.md#resuming-sessions));
`chottag sessions` shows the same command. cmux's tabs survive a relaunch, so each session
goes back where it was and never types into a busy tab:

1. its old cmux tab is still there and idle (only shells running in it):
   `tab`, the command is sent into it;
2. the tab is gone or busy but its workspace is there: `new-tab`, one new tab
   in that workspace;
3. the workspace is gone too: `new-workspace`, one new workspace per old
   workspace (named after the first session's directory), then a `new-tab`
   in it for each other session from it;
4. no cmux (or `--print`, or no tab was recorded): `print`, the command is
   printed for you to run.

Each relaunched session is marked resumed, so a second `chottag resume` does
nothing, and a session that is already running again is never started twice. A
`cmux` error fails that one session (`failed`, not marked, so it shows up
again) and the rest go on. The `print` placement without `--print` is marked
only when there is no cmux at all, since its command was shown to be run. When
cmux exists but `cmux top` fails, the commands are printed (with a warning on
stderr) and nothing is marked, like `--print`, so the next run still offers
them. The tab `chottag resume` itself runs in counts as idle: cmux types the
command there and the shell reads it once `chottag` exits. A second `chottag
resume` started while one runs fails at once (`resume_busy`; the lock is
`sessions/resume.lock`). With nothing to resume it
prints `chottag: no lost sessions to resume` and exits 0.

| Flag | Meaning |
|---|---|
| `--pick` | list the sessions numbered and read a choice from stdin: numbers separated by spaces or commas, `all`, or an empty line to cancel (refused with `--json`) |
| `--print` | only print each command, and mark nothing |

The text form is one line per session: `resumed "Fix Acme login"
(/Users/alice/acme-api) in its tab` (or `in a new tab`, `in a new
workspace`), the bare command for `print`, or `failed "<title>" (<dir>):
<error>`. A session with no title shows its directory alone.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "sessions": [
    {
      "dir": "/Users/alice/acme-api",
      "pool": "default",
      "native": "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
      "ended": "2026-10-06T18:01:00Z",
      "placement": "tab",
      "command": "cd '/Users/alice/acme-api' && claude --resume 1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
      "title": "Fix Acme login",
      "error": ""
    }
  ],
  "unrecorded": 1
}
```

The example shows every field (the docs tests require it). `placement` is `tab`, `new-tab`, `new-workspace`, `print`, `skipped` or `failed`; `error`
is present only for `failed` and `skipped`. `skipped` is a lost session whose
conversation has no transcript (text: `skipped <dir>: no conversation to
resume`, with no `command`): a real run marks it resumed so it does not come
back (`--print` and a cmux error mark nothing), and it does not fail the
command. `unrecorded` counts the conversations that were
active before the loss but that chottag never recorded
(see [`chottag sessions`](#chottag-sessions)); when it is not 0, the text form
ends with `N more conversations were active before the loss but not launched
through chottag: chottag sessions lists their commands`. `title` is as in `chottag sessions` and is omitted when empty; `--pick` shows it after each directory. If any session failed, the command exits 1 with
the error code `resume_failed` and the rows under `error.sessions`. `--pick`
with `--json`, a choice that is not a listed number or `all`, and any argument
are exit 2, code `usage`. `chottag status` shows `N sessions were lost at
18:01: chottag resume` while a batch is waiting, and `lostSessions` in its
JSON.

### `chottag name-session`

```sh
chottag name-session
```

The Claude Code hook that names a session automatically. It is not run
by hand: the chottag plugin registers it for `UserPromptSubmit`, and it reads the hook's
JSON on stdin (`hook_event_name`, `session_id`, `transcript_path`, `cwd`,
`source`, `session_title`). It does not support `--json` (it is a hook, not a
JSON command) and takes no arguments; run as a hook it always exits 0, and
only an argument or `--json` makes it exit 2. It prints either nothing or one line,
`{"hookSpecificOutput":{"hookEventName":"UserPromptSubmit","sessionTitle":"NAME"}}`,
which Claude Code applies like `/rename`.

- The name is `<title> · <base>`, title first so that a tab cut short still
  shows the topic (0.10.4 put the base first; such a name is rewritten at its
  next prompt). It is at most 80 characters: a long title is shortened, the
  base is kept. The base is the checkout's branch at `cwd`,
  last path segment only (`feat/m12-owner-discovery` gives
  `m12-owner-discovery`), read from the `.git` files (a directory, or a
  worktree's `gitdir:` file) without running git. On `main`, `master`, a
  detached HEAD or outside git it is the base the name already has, else
  `<folder> HH:MM` in local time, where `<folder>` is the checkout's folder
  (the repo, or a worktree's folder) even when `cwd` is a subfolder of it, and
  `cwd`'s own folder outside git. A name that 0.10.5 or older based on a
  subfolder of the checkout (`src 17:38`) gets the checkout's folder at its
  next prompt, keeping its time.
- The title is the session's generated title (`ai-title`) from its
  transcript. chottag reads only the first 4 MiB and the last 1 MiB of the
  transcript, and only `ai-title` and `custom-title` records (it uses the
  `ai-title` for the name), only when `transcript_path` lies under
  `projects/` of `CLAUDE_CONFIG_DIR` (else `~/.claude`), and only while the
  name has no title yet. It names nothing when `cwd` is empty or not an
  absolute path.
- A session with no generated title yet is not named at its first prompt:
  Claude Code generates a title only for a session that has no name, so
  chottag waits one prompt for it. At the second prompt it names the session,
  with the title if there is one, else by the base alone. A session that
  already has a title (a resumed one) is named at its next prompt.
- While the name is the one chottag set, every prompt checks it again: a
  session that moved to another branch (it entered a worktree) gets that
  branch as its base, and a title that appeared is added. It prints the name
  only when it changed.
- It acts only on `UserPromptSubmit`: a name set at `SessionStart` reaches the
  transcript but not Claude Code's running-session listing (agent view and
  prompt bar), and the same name sent again does not update it. A
  `SessionStart` input, from a hook you wired yourself, prints nothing.
- A session whose name chottag did not set (`-n`, `/rename`, a plan accept) is
  left alone for good. chottag keeps, per session id, only a sha256 of the last
  name it set and a flag for a session you named, in `$CHOTTAG_HOME/sessions/names/<id>`. It never
  logs or stores a title.
- If chottag has set a name for the session but the hook input carries no
  `session_title`, it does nothing: the name may have been changed in a way it
  cannot see, and it never overwrites a name you chose.
- Names have control
  characters stripped and are capped at 80 characters.
- The mode comes from [`chottag names`](#chottag-names): `on` or
  `off`. `CHOTTAG_NAME_SESSIONS` in the environment overrides it when set:
  `0` is off; any other value, including the removed `model`, is ignored.
- chottag never runs a model for a name: the topic option `names model`
  (0.10.1) was removed in 0.10.2.

Without the plugin, add the two hooks to `~/.claude/settings.json` yourself;
the snippet is in [Session names](resume.md#session-names).

## Pools

### `chottag pool`

```sh
chottag pool
chottag pool add NAME
chottag pool join ACCOUNT POOL
chottag pool leave ACCOUNT POOL
chottag pool rm NAME
```

A pool is a named set of accounts with its own serving account, remote
account, policy and pin. The top-level fields of `state.json` are the
`default` pool, which always exists. An account can be in several pools. A
session picks its pool with `CHOTTAG_POOL=NAME claude`; unset means `default`.

`chottag pool` lists the pools, `default` first and the rest sorted: name,
serving, remote, policy, the pin (under spread) and the member accounts; text output says `none` for an empty role or pool.

| Form | What it does |
|---|---|
| `pool add NAME` | create an empty pool; `NAME` is 1-16 of `a-z`, `0-9` and `-` (`bad_pool`, `pool_exists`) |
| `pool join ACCOUNT POOL` | add `ACCOUNT` to `POOL`; it stays in its other pools. In `POOL` it becomes serving if `POOL` has none and it rotates, and remote if `POOL` has none. Already a member: nothing changes |
| `pool leave ACCOUNT POOL` | remove `ACCOUNT` from `POOL`. It must stay in at least one pool (`last_pool`). A serving or remote role it held in `POOL` goes to the next eligible member, or to none; a pin on it is cleared |
| `pool rm NAME` | remove an empty pool other than `default` (`pool_not_empty`, `pool_default`). Removing the last extra pool writes `state.json` back as version 1 |

An unknown pool is `no_pool`. Every pool error exits 2. `rotate`, `plan`,
`rename` and `logout` act on the account in every pool it is in.

**Sharing an account warns.** When `pool join` leaves an account in more than
one pool, it succeeds and warns `shared_account`: the usage limit is shared,
so the pools affect each other. With a `spread` pool among them it says that
their sessions compete for the account and that heavy use in one pool moves
the other's sessions off it (their prompt caches go cold); with every pool on
`serial` it says that if the account serves both, they use up its 5-hour
window together and switch away from it at the same time. `chottag policy
spread --pool POOL` repeats it for each shared account in `POOL`.

**An older daemon.** A daemon older than 0.8.0 (or one reporting no usable
version) cannot read the version-2 `state.json` pools write: its requests would
go out on Home's own login, and it cannot restart itself onto 0.8.0 once it
cannot read the file. So `pool add` refuses while one runs (`daemon_predates_pools`,
exit 2: run `chottag daemon restart` first), and `pool join`, when the pool
already exists, warns with the same code. The shim backstops it: once an extra
pool exists, against such a daemon every `claude` session, `default` included,
exits 2 without starting Claude Code (`chottag: the running daemon (0.7.1)
predates pools, so a "work" session would not stay in its pool; run: chottag
daemon restart`). With no extra pool, nothing changes. None of this applies when
no daemon runs or it is 0.8.0 or later.

**Notices name the pool.** With more than one pool, a desktop notice says
which pool it is about: `chottag: work: switched to C`, `chottag: work: no
account to switch to`. A spread move names the account's pools that spread
(`chottag: work, personal: moved 2 sessions from B to C`). Each pool keeps its
own "no account to switch to" episode, so one pool's cannot hide another's.
With only `default` the texts are unchanged.

`update --version` below 0.8.0 is refused while pools beyond `default` exist,
exit 2 with `pools_block_rollback`, before anything is downloaded: remove the
extra pools with `chottag pool rm` first.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "pools": [
    {
      "name": "default",
      "serving": "personal",
      "remote": "personal",
      "policy": "serial",
      "pin": "",
      "accounts": ["personal"]
    }
  ]
}
```

`pin` is `""` unless the pool's policy is `spread`. `accounts` is an array,
empty for an empty pool.

### `chottag pool add`

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "pool": "work"
}
```

### `chottag pool join`

```json
{
  "version": 1,
  "ok": true,
  "warnings": [
    {"code": "shared_account", "message": "personal is now in default and work and shares one usage limit between them: if personal serves both, they use up its 5-hour window together and switch away from it at the same time."}
  ],
  "account": "personal",
  "pool": "work",
  "pools": ["default", "work"],
  "changed": true
}
```

`pools` is every pool the account is in afterwards. `changed` is false when it
was already a member.

### `chottag pool leave`

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "account": "personal",
  "pool": "work",
  "pools": ["default"],
  "changed": true
}
```

`pools` is what the account is in afterwards. Leaving a pool the account is not
in is `not_in_pool`, so `changed` is always true here.

### `chottag pool rm`

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "pool": "work"
}
```

`pool` names the removed pool.

## Auto-switch

```sh
chottag auto [VERB]
```

Shows, or with a verb changes, auto-switch settings: `on` and `off` toggle
it (on by default); `mode M` picks the planner mode; `set KEY VALUE` and
`reset` override or clear one setting. See
[auto-switch.md#switch-points](auto-switch.md#switch-points) and
[auto-switch.md#settings](auto-switch.md#settings) for every key `set`
accepts and what each mode does. `auto` takes no flags.

### `chottag auto`

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "enabled": true,
  "mode": "balanced",
  "switchPoints": {
    "5h.pro": 88,
    "5h.max5x": 90,
    "5h.team": 93,
    "5h.max20x": 98,
    "7d.pro": 93,
    "7d.max5x": 98,
    "7d.team": 98,
    "7d.max20x": 99
  },
  "hold5h": "10m",
  "hold7d": "1h",
  "cooldown": "5m",
  "overrides": ["5h.max5x", "hold5h", "hold7d", "cooldown"],
  "accounts": [
    {
      "name": "work",
      "plan": "max5x",
      "tier": "max5x",
      "units": 5,
      "fiveHourPct": 42.5,
      "fiveHourResetsAt": "2026-09-28T19:00:00Z",
      "sevenDayPct": 10,
      "sevenDayResetsAt": "2026-10-03T00:00:00Z",
      "stale": false
    }
  ],
  "decision": "holding work (5h 42%, resets in 5h)",
  "lastSwitch": {
    "from": "personal",
    "to": "work",
    "trigger": "threshold",
    "window": "5h",
    "pct": 90,
    "at": "2026-09-28T09:00:00Z",
    "retried": true
  }
}
```

Under `chottag policy spread` the `decision` is `spread: next session → B (5h
74% left, resets in 45m)` (the account a new session would get now and why: the
binding window of the winner, or `soonest reset` when the tie-break decided),
or `spread: no account can take a new session`. The pick is also `auto.next`.
Auto-switch does not switch `serving` for a switch point then; see
[how it works](how-it-works.md#spreading-sessions-spread).

## Daemon

### `chottag daemon start`

```sh
chottag daemon start
```

Starts the daemon in the background unless it is already running. It takes
no flags. (The shim already does this on demand, the first time `claude`
runs.)

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "pid": 4242,
  "port": 47821,
  "started": true
}
```

### `chottag daemon stop`

```sh
chottag daemon stop [--force]
```

Stops the daemon; the next `claude` launch starts it again. It refuses
while a supervisor would relaunch it, or while a `claude` session is live,
unless `--force`.

| Flag | Meaning |
|---|---|
| `--force` | stop even under a supervisor or with live claude sessions |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "pid": 4242,
  "stopped": true,
  "alreadyExited": false,
  "temporary": false
}
```

### `chottag daemon restart`

```sh
chottag daemon restart [--force]
```

Stops the daemon, then starts it again. Unlike `stop`, a live session does
not refuse it — it only sees a brief interruption.

| Flag | Meaning |
|---|---|
| `--force` | restart even under a supervisor |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "oldPid": 4242,
  "pid": 4300,
  "port": 47821,
  "relaunchedBy": "chottag",
  "upstreamChanged": {"from": "", "to": "http://127.0.0.1:3128"},
  "liveSessions": 1
}
```

### `chottag daemon logs`

```sh
chottag daemon logs [-n N] [-f]
```

Prints the last `N` lines of `daemon.log`. Since 0.9.1 each line starts with
its local time, `2006-01-02 15:04:05`. `-f` keeps printing lines as
they are written. does not support `--json`.

| Flag | Meaning |
|---|---|
| `-n N` | number of lines to print |
| `-f` | keep printing lines as they are written |

### `chottag daemon run`

```sh
chottag daemon run [--claude PATH] [--log PATH] [--upstream-proxy URL]
```

Runs the daemon in the foreground: the routing proxy, credential refresh
and auto-switch. The shim starts this on demand; running it yourself is
for development or a supervisor unit. does not support `--json`.

| Flag | Meaning |
|---|---|
| `--claude PATH` | path to the real `claude` binary (default: the cached real `claude`, else the one on PATH, looked up again on every refresh; never chottag's own shim) |
| `--log PATH` | request log path; empty disables request logging |
| `--upstream-proxy URL` | route chottag's own upstream traffic through this proxy (e.g. `http://127.0.0.1:3128`) |

## Tracing and developer tools

### `chottag trace`

```sh
chottag trace
chottag trace off
```

With no verb, shows whether the daemon's trace mode is on and when it
expires. `trace off` stops it early. Neither takes a flag.

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "tracing": true,
  "until": "2026-09-28T15:00:00Z",
  "lastTraced": {"claudeVersion": "2.1.282", "at": "2026-09-20T00:00:00Z"}
}
```

### `chottag trace on`

```sh
chottag trace on [--for DUR]
```

Switches the daemon's trace mode on for `DUR` (a Go duration; default 1h,
at most 24h).

| Flag | Meaning |
|---|---|
| `--for DUR` | how long to trace (a Go duration, at most 24h; default 1h) |

```json
{
  "version": 1,
  "ok": true,
  "warnings": [],
  "tracing": true,
  "until": "2026-09-28T15:00:00Z",
  "lastTraced": {"claudeVersion": "2.1.282", "at": "2026-09-20T00:00:00Z"}
}
```

### `chottag trace mark`

```sh
chottag trace mark TEXT...
```

Adds a marker line to the trace log. does not support `--json`.

| Flag | Meaning |
|---|---|
| `--log PATH` | trace log path |

### `chottag trace summarize`

```sh
chottag trace summarize [--all]
```

Prints the route table recorded since the last `trace on` (`--all`: the
whole log). does not support `--json`.

| Flag | Meaning |
|---|---|
| `--log PATH` | trace log path |
| `--all` | summarize the whole log, not only since the last trace on |

### `chottag trace run`

```sh
chottag trace run [flags]
```

A developer tool: a separate, observe-only proxy that never carries real
traffic. does not support `--json`.

| Flag | Meaning |
|---|---|
| `--listen ADDR` | proxy address (loopback) |
| `--log PATH` | trace log path |
| `--shapes` | record JSON shapes (types only) of bodies |
| `--limit-fingerprint` | record a redacted usage-limit classifier fingerprint (header names, an allowlist of rate-limit header values, `error.type`, and an extracted reset timestamp) for responses with status ≥ 400 — never the body |
| `--intercept SUFFIXES` | comma-separated host suffixes to intercept |
| `--keychain-service NAME` | override the macOS Keychain service name for `--swap` slots |
| `--swap CLASS=DIR` | send `CLASS` (`serving`\|`remote`) requests with the login in account dir `DIR` (repeatable, experimental) |

### `chottag trace env`

```sh
chottag trace env [--listen ADDR]
```

A developer tool: prints the shell export lines for a `trace run` session.
does not support `--json`.

| Flag | Meaning |
|---|---|
| `--listen ADDR` | proxy address |

### `chottag proxy run`

```sh
chottag proxy run [flags]
```

Runs the routing proxy in the foreground, without the daemon around it.
does not support `--json`.

| Flag | Meaning |
|---|---|
| `--listen ADDR` | proxy address (loopback) |
| `--log PATH` | request log |
| `--claude PATH` | path to the real claude binary used to refresh a slot login (default: the cached real `claude`, else the one on PATH, looked up again on every refresh; never chottag's own shim) |
| `--upstream-proxy URL` | route chottag's own upstream traffic through this proxy (e.g. `http://127.0.0.1:3128`) |

## Claude Code mod

The `chottag` plugin carries a **mod**: JavaScript that runs inside Claude
Code 2.1.287 or newer (`plugin/hooks/`). It adds a guard for `/login` and
`/logout`, a status card above the prompt, notices, and the `/ct`
commands. It is only a view and a guard: the shim and the proxy decide which
account serves a request, and nothing depends on the mod. An older Claude
Code ignores it, and the skill still works. It does not run in `claude -p`,
the VS Code chat or cloud sessions.

It talks to chottag only through the CLI (`chottag statusline --json`,
`chottag status` and the verbs below), so it never reads `~/.chottag`'s
files, a slot or a token. It finds the binary as `chottag` on `PATH`, else
`~/.chottag/bin/chottag` (`$CHOTTAG_HOME/bin/chottag` when that is set). A
session counts as a chottag session when `HTTPS_PROXY`'s user name is
`chottag`; the variable's value is never printed, logged or stored.

### The `/ct` commands

| Command | Runs | Shows |
|---|---|---|
| `/ct`, `/ct status` | `chottag status` | its text |
| `/ct next` | `chottag next` (with `--pool P` in a session of pool `P`) | its text |
| `/ct tag NAME` | `chottag tag NAME` (with `--pool P` likewise) | its text |
| `/ct pool` | `chottag pool` | its text |
| `/ct names [on|off]` | `chottag names [on|off]` | its text |
| `/ct help`, or anything else | nothing | this list |

`NAME` must be a valid account name, `[A-Za-z0-9][A-Za-z0-9._-]{0,31}` (so it
can never read as an option, such as `--unpin`), or `/ct` prints the list. The
arguments go to the CLI as an argument list, never through a shell. The name
`/chottag` belongs to the skill, so the command is `/ct`.
`next` and `tag` wait up to 15 seconds, and are never run a second time: if one
times out, `/ct` says so and you check `/ct status`.

### The `/login` guard

In a chottag session, `/login` and `/logout` would change Claude Code's own
login, not a chottag account, so the mod stops them and says:

```text
`/login` here would change Claude Code's own login (your Home account), not a chottag account. To add or repair a chottag account: `chottag login <name>` in a terminal. To change Home anyway: start a session with `CHOTTAG_BYPASS=1 claude`, or run `claude auth login` in a terminal.
```

`/logout` says the same with "log out of" in place of "change":

```text
`/logout` here would log out of Claude Code's own login (your Home account), not a chottag account. To add or repair a chottag account: `chottag login <name>` in a terminal. To change Home anyway: start a session with `CHOTTAG_BYPASS=1 claude`, or run `claude auth login` in a terminal.
```

There is no override inside the session. In a bypassed session
(`CHOTTAG_BYPASS=1`) or one chottag does not route, both commands run as
usual.

### The card

Above the prompt the mod draws a compact card with a blue bar on its left, and
keeps what other mods draw under it. It is built from `chottag statusline
--json` and refreshed every 15 seconds. The segments flow left to right, in
this order, 3 spaces apart: the title, `Serving C → next B`, the 5-hour
window, the weekly window, the remote, the ready count and the update. A segment that does
not fit starts the next row and is never split; a row is never padded or
stretched, and none is wider than the band less 4 columns (Claude Code draws
its `[-]` control at the top right). Two rows from 100 columns, three from 60:

```text
▌ c» chottag   Serving C → next B   5-hour 28% ███░░░░░░░ resets in 3h 20m (01:40)   weekly 68% ████▓▓▓░░░ resets Mon 18:00
▌ Remote A · Remote Control, connectors and artifacts use it   1 of 3 accounts ready   update 0.9.1 available
```

```text
▌ c» chottag   Serving C → next B   5-hour 28% · resets in 3h 20m (01:40)
▌ weekly 68% · resets Mon 18:00   Remote A · Remote Control, connectors and artifacts use it
▌ 1 of 3 accounts ready   update 0.9.1 available
```

The richest variant that fits in that many rows is used: bars and full resets,
then no bars, then short resets (`↻ 3h20m`). Otherwise, and below 60 columns, it
is one line: `c» C → B · 5h 28% · 7d 68% · ↻ 3h20m`.

- The title is `c» chottag`, with ` dev` after it for an install label and
  ` · pool work` outside `default`.
- `Serving C` is the session's account. `Serving + remote C` when one account
  is both. When `spread` placed the session on another account it reads
  `This session B  pool serves C`. `Remote A` names the account that owns
  Remote Control, connectors and artifacts; with no remote account it reads
  `Remote none (uses your own Claude login)`. A chottag older than 0.9.0 does
  not report its remote account, so the card leaves the segment out.
- `→ next B` names the account that would serve next (`next` in
  [`chottag statusline`](#chottag-statusline)'s JSON), and `→ next: none
  ready` (yellow) says no account could take over. Under `spread` it is the
  account the next new session would get (the daemon's `auto.next`, or the
  pool's `next`), or `→ next: none ready` when the daemon has none. It is left
  out when the running daemon is older than 0.10.10 or its
  version cannot be ordered, and with a chottag older than 0.10.9.
- Each window shows the rounded percent (`–` when unknown), a 10-cell bar and
  its reset. The bar lays two bars over each other: the window's use, and how
  much of the window has gone by (from its reset; 5 hours, 7 days). Cells
  both cover are `█`; cells used ahead of the clock are `▓`, so you will hit
  the limit before the reset; time gone but not used is `▒`, slack; the rest
  is `░`. `5-hour 81% ███████▓░░` is slightly ahead of the clock, `weekly 85%
  ███▓▓▓▓▓▓░` far ahead. With the reset unknown it is a plain usage bar. The window closer to its switch point is bold. An older chottag
  reports one reset only, and cannot say which window it belongs to, so it is
  its own segment after the windows: `next reset in 2h 10m (15:20)`.
- A reset is in local time, in the system's 12- or 24-hour style: `in 42m`
  under an hour (rounded down), `in 3h 20m (01:40)` under a day, `Mon 18:00`
  within 6 days, `Oct 9, 18:00` beyond that. It counts down on every redraw.
  A reset that is not known, or has passed, is left out.
- The ready count is `N of M accounts ready`, with `update 0.9.1 available`
  when there is one.
- One empty line sits above the card, so it does not touch the output above it.
  It counts as a row of the band's limit: when the rows are short, it is the
  first thing dropped.
- When the plugin is older than the installed chottag, the card adds `plugin
  0.9.0 · chottag 0.9.1: update the plugin`, and one toast says so per
  chottag version. The mod asks `chottag version --json` for it (at most every
  10 minutes). Update the plugin as `chottag update` prints it (see
  [`chottag update`](#chottag-update)).
- Colour: the left bar, the title and the account are chottag
  blue (amber with a label). The percent and the `█` cells show the use:
  green below 70%, yellow below 90% and red from 90%, and red while the
  account is limited. The pace has its own colours: `▓` magenta (faster
  than the clock), `▒` dim cyan (slower).
  `NO_COLOR` turns colour off.
- Other states, as a one-row card: `c» chottag · down: the daemon is not
  answering` (red), `c» chottag · off: this session is not routed through
  chottag` (dim), `c» chottag · up: no account is serving` (dim), `c» …`
  before the first refresh answers, and `c» ?` after three failed refreshes
  (the last good card stays until then). With no chottag binary, nothing is drawn.

If your own `statusLine` also runs `chottag statusline`, both show; drop
either.

### Notices

The mod compares each refresh with the last one and shows a toast:

| When | Text |
|---|---|
| The session's account changes | `chottag: now on C (was B: limit)` (the reason when chottag knows it) |
| An update is available | `chottag 0.9.1 is available. Run: chottag update`, once per version per machine |
| The remote account needs a login, or its token stays stale for 2 refreshes | `chottag: remote account A needs attention: run chottag login A`, at most once an hour per account |

When a claude.ai connector call (`mcp__claude_ai_*`) comes back as an access
refusal, the mod adds one line to the result Claude reads, *(chottag sent this
connector call as account A, the remote account of pool default)*. If the
result is not text, the same line is a toast.

## Error codes

| Code | Exit | What happened, and what to do |
|---|---|---|
| `usage` | 2 | the command line was wrong; fix it and retry |
| `json_unsupported` | 2 | this command refuses `--json`; drop the flag |
| `internal` | 1 | an unexpected internal failure (an unreadable state file, a failed write); see the message |
| `unknown_account` | 1 | no account matches the name, email or prefix given |
| `ambiguous_account` | 1 | the prefix given matches more than one account; use a longer one |
| `no_candidate` | 3 | no account can take the serving role right now; `error.skipped` lists why each was passed over |
| `not_found` | 1 | the object `chottag own` was asked about is not in `owners.json` |
| `login_failed` | 1 | `claude auth login` did not complete |
| `role_held` | 3 | the account holds the serving or remote role; retry with `--force` |
| `out_of_tree` | 3 | a path given resolves outside `$CHOTTAG_HOME` |
| `confirmation_required` | 3 | the action needs a typed confirmation that was not given |
| `aborted` | 1 | the user declined a confirmation prompt |
| `revoke_failed` | 1 | `claude auth logout` (the revoke) did not complete |
| `credential_delete_failed` | 1 | the slot's stored credential could not be deleted |
| `no_slots` | 1 | no account slot directories were found to adopt |
| `no_accounts` | 1 | no account is registered yet |
| `not_chottag_home` | 1 | `$CHOTTAG_HOME` (or `~/.chottag`) does not look like a chottag install |
| `purge_failed` | 1 | `uninstall --purge` could not delete the tree |
| `foreign_daemon` | 1 | a daemon on the expected port belongs to another install |
| `unhealthy` | 1 | the daemon did not answer a health check |
| `unreadable_record` | 1 | `daemon.lock`'s record could not be read |
| `start_failed` | 1 | the daemon did not start |
| `supervised` | 3 | a supervisor would relaunch the daemon; retry with `--force` |
| `live_sessions` | 3 | a live claude session is using the daemon; retry with `--force` |
| `signal_failed` | 1 | sending a signal to the daemon process failed |
| `stop_timeout` | 1 | the daemon did not exit within the timeout |
| `stop_failed` | 1 | the daemon could not be stopped |
| `supervisor_no_relaunch` | 1 | a supervisor holds the daemon, but would not relaunch it after a stop |
| `session_registry_unreadable` | 1 | the live-session registry could not be read |
| `name_taken` | 2 | the account name given is already in use |
| `doctor_problems` | 3 | `doctor` found one or more problems; `error.checks` and `error.problems` carry every row and the count |
| `update_failed` | 1 | `chottag update` could not install the release (or back up `state.json` first), or `--check` could not reach GitHub |
| `update_in_progress` | 1 | another `chottag update` holds the update lock (`run/update.lock`) |
| `bad_policy` | 2 | `chottag policy` takes `serial` or `spread`, nothing else |
| `no_pool` | 2 | the pool named does not exist (`chottag pool` lists them) |
| `bad_pool` | 2 | a pool name must be 1-16 of `a-z`, `0-9` and `-` |
| `pool_exists` | 2 | `pool add` named a pool that exists (`default` always does) |
| `daemon_predates_pools` | 2 | `pool add` while the running daemon is older than 0.8.0 or reports no usable version: it cannot read the version-2 `state.json`; run `chottag daemon restart` first (`pool join` only warns) |
| `pool_not_empty` | 2 | `pool rm` of a pool that still has accounts; `pool leave` them first |
| `pool_default` | 2 | `pool rm default`: the default pool cannot be removed |
| `last_pool` | 2 | `pool leave` would leave the account in no pool |
| `not_in_pool` | 2 | the account is not in the pool named (`--pool`, `pool leave`) |
| `pool_ambiguous` | 2 | `tag NAME` or `remote NAME` for an account in several pools, without `--pool` |
| `pools_block_rollback` | 2 | `update --version` below 0.8.0 while pools beyond `default` exist: `chottag pool rm` them first |
| `resume_busy` | 1 | another `chottag resume` is running (it holds `sessions/resume.lock`) |
| `resume_failed` | 1 | `chottag resume` could not relaunch one or more sessions (a `cmux` error); `error.sessions` has every row, and a failed one stays in the batch |
| `spread_next` | 2 | `next` (or a bare `tag`) under `chottag policy spread`: chottag places sessions itself; pin with `chottag tag NAME`, or `chottag policy serial` |
| `move_refused` | 2 | `move`: the account is out of rotation, needs a login, has its login refused or is limited (always), or is above a switch point and `--force` was not given; `error.reason` says which |
| `no_session` | 2 | `move` was not run in a chottag session and no live session matches `--session` (or the session has no sid); pass `--session SID` (the `sid` in `chottag status --json`, `sessions[]`) |
| `session_ambiguous` | 2 | `move --session` matched more than one live session; give more of the sid |
| `move_serial` | 2 | `move` in a pool under `serial`: there is nothing to place; `chottag policy spread` first, or `chottag tag NAME` to move every session |

## Warning codes

| Code | Meaning |
|---|---|
| `limited` | the account named is currently limited |
| `out_of_rotation` | an account was skipped because it is excluded from rotation |
| `no_rotation_left` | no account is left in rotation to switch to (or, naming a pool, none left in that pool) |
| `pool_not_changed` | `login NAME --pool P` for an account that already exists and is not in `P`: `--pool` applies only to a new account; `chottag pool join` adds it |
| `owners_recovered` | `owners.json` was corrupt and has been moved aside |
| `email_registered` | the email logged in belongs to an account already registered |
| `identity_suspect` | `adopt` (or `setup`, `update`) read a slot whose email changed to a serving account's with the organisation unchanged, and left the stored identity alone; run `chottag login NAME` to repair it |
| `revoke_failed` | the revoke step failed, but the command continued |
| `name_no_slot` | a name in `--name` matches no slot directory |
| `left_in_place` | something that could have been removed was left in place |
| `session_registry_unreadable` | the live-session registry could not be read, but the command continued |
| `live_sessions` | a live claude session exists; it will pick up the change on its next request |
| `upstream_changed` | the daemon's upstream proxy setting changed on this restart |
| `supervisor_relaunch` | a supervisor relaunched the daemon |
| `new_daemon` | a new daemon instance started where an old one was expected |
| `rc_not_written` | the shell rc file was not updated |
| `adopt_failed` | the inner `adopt` step (run by `setup`) failed |
| `update_deferred` | an available update was not installed |
| `restart_failed` | the daemon did not restart after an update |
| `prune_failed` | an old release or backup could not be pruned |
| `install_record` | the install record could not be read or written |
| `attestation_skipped` | release attestation verification was skipped |
| `pre_attestation` | the release predates attestation and was installed without verifying one |
| `update_cache` | `update --check` could not record its result in `status.json` |
| `shared_account` | `pool join` left an account in more than one pool (or `policy spread` found one in the pool): they share one usage limit, so the pools affect each other |
| `daemon_predates_pools` | `pool join` found the running daemon older than 0.8.0 (or reporting no version): it cannot read a version-2 `state.json`, so its requests fall back to Home's own login; run `chottag daemon restart` (`pool add` refuses instead: see the error code) |
| `daemon_predates_spread` | `chottag policy spread` (or `tag NAME` under spread) found the running daemon older than this binary: it ignores the policy and may reset it to serial; run `chottag daemon restart` first |
| `usage_import_failed` | `stats` could not import some transcripts and reported from the ledger as it stood; the message names the kind of failure, never a path |
| `usage_import_skipped` | `stats` skipped N transcript files or folders it could not read (a permission error, say) and imported the rest; the next run tries them again; the message is a count, never a path |
| `daemon_not_running` | `move` found no daemon: the request applies when one starts and the session next makes a request |
| `daemon_predates_move` | `move` found the running daemon older than 0.10.10 (or reporting no orderable version): it ignores move requests; run `chottag daemon restart` |
