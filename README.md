# ai-pace

See your AI subscription usage in one terminal view. Each row shows a quota from a local CLI or [CodexBar](https://github.com/steipete/CodexBar) and a pace marker that helps you spot which limits you might hit before the next reset.

## Example

Sample output with fictional usage data, shown without color.

```text
Codex       5h             ━━━━━━━┄┄┄┄┄┄┃┄┄┄┄┄┄┄┄┄   32% 2h00m
            7d             █████████████┃███░░░░░░   73% 3d00h  wait 26h39m
Claude      5h             ━━━━━━━━━┃━━━━━┄┄┄┄┄┄┄┄   65% 3h00m  wait 75m
            7d             █████░░░░░┃░░░░░░░░░░░░   23% 3d16h
Antigravity Gemini 5h      ━━┄┄┄┄┄┄┄┃┄┄┄┄┄┄┄┄┄┄┄┄┄   10% 2h57m
Copilot     Monthly        ██████┃████████████████  100% 18d09h used up in 8d00h
            Extra          ████┃█████░░░░░░░░░░░░░   40% $4.80/$12  wait 109h48m
```

Windows shorter than a day (5h) are drawn as a thin line and longer ones (7d, monthly) as a solid block, so you can pick out the short-term or long-term view at a glance. `━` or `█` shows usage, `┄` or `░` shows the remaining allowance, and `┃` marks the fraction of the current period that has elapsed. The percentage is the share used. The countdown shows time until reset.

- **Codex 5h** has used 32% of its allowance with 60% of the period elapsed. The green bar ends before the marker, so there's room to spare.
- **Claude 5h** has used 65% in the first two hours (40%). The red bar crosses the marker. With no further use, the marker will catch up in 75 minutes (25% of five hours).

A trailing `wait` estimate appears only when usage is ahead of pace. It rounds up to the next minute and assumes usage stays constant. At 100% or more, the marker turns yellow and stops at the estimated time of exhaustion. `used up in 8d00h` means the allowance lasted eight days. The countdown still shows time until reset.

For Copilot Monthly, the first paid billing record provides an estimate. Otherwise ai-pace records the first full sample it sees in `exhausted.json`. If you check infrequently, the limit may have been reached earlier. The marker resumes moving when usage drops below 100% or a new period starts.

Claude reset times persist separately in `claude-periods.json` so they survive partial refreshes. A reported reset time takes priority. If the time is missing, ai-pace drops the saved estimate when the window expires, its duration changes, or usage falls by more than one percentage point. This last rule is a heuristic for early resets. A change in reported account email or login method also clears stored windows. CodexBar may omit these fields, so some plan changes can go undetected. Usage percentages always come from the latest sample. Rows without enough timing data omit the marker. Copilot’s **Extra** row shows spending against the monthly budget in place of a countdown. Its marker starts at the first paid billing record.

## Sources

The first interactive run offers to set up your sources. Run `ai-pace setup` again after installing or removing a CLI, or use `ai-pace setup --check` for a read-only preview.

Discovery checks the local CLI paths and Claude status line snapshot. It does not contact providers, verify subscriptions or sign you in. For example, finding `gh` suggests Copilot even if you only use GitHub for version control.

- Review additions (`+`) and removals (`-`). A missing CLI may just be outside your current PATH.
- Type source numbers separated by commas to narrow or reorder the selection. Check the proposed list, then enter `y` to save. Enter or `n` leaves the file unchanged.
- Setup preserves your budget, display filters and width. Run `ai-pace -refresh` after a rescan. With no detections, setup keeps the previous configuration.

For manual setup, put this line **above all section headers** in `~/.config/ai-pace/config.toml` (on Windows, `%USERPROFILE%\.config\ai-pace\config.toml`). Include only the providers you use.

```toml
sources = ["codex", "claude-cli", "copilot", "antigravity"]
```

| Source | Prerequisite |
| --- | --- |
| codex | A signed-in Codex CLI on PATH supporting `codex app-server` and `account/rateLimits/read`. |
| claude-cli | Signed-in Claude Code supporting local `claude -p /usage --output-format json`. Includes model-specific weekly quotas such as Fable. |
| claude | The Claude Code status line setup below. This snapshot updates only when Claude Code sends quota fields. |
| copilot | GitHub CLI signed in to github.com. See the overage section for legacy request billing. |
| antigravity | A signed-in Antigravity CLI with `agy usage --json` and grouped quota buckets. |
| typesafe | Jev credits via CodexBar. Enable TypeSafe in CodexBar and verify with `ai-pace -source typesafe -refresh`. Add `"typesafe"` to direct sources or use the full `codexbar` source. |
| litellm | A LiteLLM proxy virtual key whose spend budget you share across tools. Configure it in `[litellm]` as described in [LiteLLM budget](#litellm-budget). |
| codexbar | Optional. Supplies other enabled providers. Explicit sources take precedence. |

Sources run concurrently. Use `-refresh` after changing sources. A missing direct source appears as unavailable if another source succeeds. The display filter only controls which rows appear.

### Claude Code CLI

Use `"claude-cli"` in `sources` and run `ai-pace -refresh`. Keep `"claude"` as the display filter name. Use only one Claude source. On Windows, ai-pace also looks for `%USERPROFILE%\.local\bin\claude.exe` if the command is missing from PATH.

Each refresh runs the local `/usage` command with tools disabled. Tested on Claude Code 2.1.346. Only quota rows from the English local command result are retained. A model appears only when the CLI reports its weekly limit. If the command fails or its output is unsupported, ai-pace uses the last status line snapshot below, which has no model-specific rows. Check the sample age.

### Claude Code status line

After installing ai-pace on PATH, merge the following setting into your Claude Code settings if you want a simple quota status line. This replaces any existing status line command. See the [Claude Code documentation](https://code.claude.com/docs/en/statusline) for custom integrations.

```json
{
  "statusLine": {"type": "command", "command": "ai-pace -capture-claude"}
}
```

This command reads JSON from stdin, prints the available quota percentages and saves only the five-hour and seven-day windows with a timestamp in `claude-status.json`. It does not query Claude or run a model turn. Before the first sample, Claude usage is unavailable. Check the sample age when Claude Code is idle.

## Installation

Install Go (see [go.mod](go.mod) for the required version), then configure [sources](#sources). On macOS and Linux, the default is `codexbar` on your PATH with its enabled providers. Windows asks you to configure direct sources.

### Install or update

Run these commands from the repository root to install a standalone executable for your user account.

```sh
mkdir -p "$HOME/.local/bin"
GOBIN="$HOME/.local/bin" go install .
```

If `~/.local/bin` is missing from your `PATH`, add the following line to your shell configuration (`~/.zshrc` for zsh) and open a new terminal.

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Run `command -v ai-pace` to check which executable your shell will use. You can now run `ai-pace` from any directory. After pulling changes, repeat the `GOBIN="$HOME/.local/bin" go install .` command to update the installed copy.

### Update the installed executable

Run `ai-pace update --check` to compare revisions, then `ai-pace update` to install the latest `main`. Both commands show commit dates in your local time zone and a GitHub history link. If the revisions differ, the updater fetches the target commit to show its subject and a comparison link when the installed revision is known. `--check` skips checkout, build and installation. Builds without embedded Git metadata may show an unknown installed revision.

Installation requires Git, Go and write access to the executable directory. The updater builds in a temporary checkout and leaves your working tree and usage settings alone. On Windows it keeps one backup at `ai-pace.exe.previous`.

To try a pull request, use `ai-pace update --pr 20 --check` and then `ai-pace update --pr 20` with the desired PR number. Only install code you trust, including code from forks. The PR must include self-update support. Run `ai-pace update` to return to main.

### Build locally for development

Build and run from the repository root to try changes without updating the installed copy.

```sh
go build -o ai-pace .
./ai-pace
```

## Usage

The examples below use the installed command. For a local build, use `./ai-pace` instead.

Each run requests fresh data. With a cached result, ai-pace waits up to three seconds. Each source updates its rows as soon as it finishes, so a slow source can keep showing its previous values while others already show new data. During a background refresh, the header shows the newest and oldest sample ages when they differ. Run again or use `-cached` to see further updates. The first run waits for the fetch to finish.

| Command | Behavior |
| --- | --- |
| `ai-pace -cached` | Read the last saved result immediately without network access. |
| `ai-pace -refresh` | Wait for a fresh result. |
| `ai-pace -source codex` | Run one source in the normal refresh worker and wait, without updating the shared usage cache or history. Use a source name such as `copilot`, `antigravity` or `claude-cli`. Add `-refresh` to run in the foreground instead. |
| `ai-pace -width 16 -plain` | Use a narrower bar and disable color for this run. |
| `ai-pace -input FILE` | Read a saved `codexbar usage --json` file. Keep raw exports private because they may contain personal data. |
| `ai-pace -json` | Print the same rows as JSON. Combine it with any of the commands above, for example `ai-pace -json -source litellm`. See [JSON output](#json-output). |
| `ai-pace -providers litellm,codex` | Show only these providers for this run, overriding `display.providers`. |
| `ai-pace -max-age 60s` | Print saved data at once and never wait. Start a background refresh only if the last refresh started at least this long ago. Meant for status lines and other frequent callers. |

The header shows `fresh` for a new result, `cache` for saved data, or `file` for an imported snapshot. `updating` means a refresh is running. `refresh failed` means the last attempt failed. `latest` shows the newest displayed sample’s local collection time (YYYY-MM-DD HH:MM:SS), including when reading cached data. It is omitted when no timestamps are available. `oldest` is the age of the oldest displayed sample. Pace markers are recalculated at display time, even for cached data.

### JSON output

`-json` replaces the table with one JSON object for scripts and AI agents. Colors, the header and the bar are left out. Pace values are calculated just as for the table. Times are UTC RFC 3339 strings.

```json
{
  "status": "cache",
  "generated_at": "2028-02-15T12:00:00Z",
  "providers": [
    {
      "provider": "litellm",
      "name": "LiteLLM",
      "available": true,
      "updated_at": "2028-02-15T11:59:00Z",
      "windows": [
        {
          "title": "Daily",
          "used_percent": 65,
          "window_minutes": 1440,
          "resets_at": "2028-02-15T15:00:00Z",
          "resets_in_minutes": 180,
          "elapsed_percent": 87.5,
          "ahead_of_pace": false,
          "spent": 32.5,
          "limit": 50,
          "currency": "USD"
        }
      ]
    }
  ]
}
```

- `status` matches the table header: `fresh`, `cache`, `cache, updating`, `cache, refresh failed`, `file`, or `single` for `-source`.
- Each provider appears once per account. `available` is `false` when the source returned no usage, and `windows` is then empty.
- Each window is one table row, and `title` is the row label, such as `5h`, `7d`, `Monthly`, `Extra`, `Daily` or `Gemini 5h`.
- A field is omitted when its value is unknown. For example, a row without enough timing data has no `elapsed_percent`.

| Field | Meaning |
| --- | --- |
| `used_percent` | Share of the allowance used, rounded to 0.1. It can exceed 100. Absent for a manual Copilot budget with a missing amount. |
| `window_minutes`, `resets_at`, `resets_in_minutes` | Period length, reset time, and minutes until reset rounded up (0 once expired). |
| `elapsed_percent` | Share of the period elapsed now. The table draws the pace marker here, except that a used-up row's marker stays at `exhausted_at`. |
| `ahead_of_pace` | `true` when `used_percent` exceeds `elapsed_percent`. The table shows these bars in red. |
| `wait_minutes` | Minutes of no use needed to get back on pace, the table's `wait` estimate. |
| `wait_for_reset` | `true` when the allowance is used up and only the reset helps. |
| `exhausted_at` | Estimated time the allowance reached 100%, used for the table's `used up in` label. |
| `spent`, `limit`, `currency` | Money rows such as LiteLLM budgets and Copilot extra spend. |

New fields may be added later. Existing fields keep their names.

### Show usage in another status line

To add ai-pace data to your own Claude Code status line script, call it with `-json -max-age`. The command reads the cache and returns at once, so Claude Code does not cancel it when the next update arrives. A detached worker refreshes the cache at most once per `-max-age`, and the next status line update shows its result. Its start time is recorded in `usage.json.lock`, so a failing source is not retried on every update. Before the first refresh completes, the command exits with status 1.

This bash example with [jq](https://jqlang.org/) appends the LiteLLM budget to a status line.

```sh
#!/usr/bin/env bash
input=$(cat)
# ...build $OUT from $input...
USAGE=$(ai-pace -json -max-age 60s -providers litellm 2>/dev/null | jq -r '
  .providers[].windows[] | select(.used_percent != null)
  | "\(.title) \(.used_percent | round)%"
    + (if .elapsed_percent then "/\(.elapsed_percent | round)%" else "" end)
    + (if .spent then " $\(.spent * 100 | round / 100)" else "" end)')
[ -n "$USAGE" ] && OUT="$OUT  $USAGE"
printf '%s' "$OUT"
```

This prints something like `Daily 65%/88% $32.5`. Claude Code runs the status line only on events by default. Add `"refreshInterval": 60` to the `statusLine` setting to keep usage current while the session is idle. Sources that read credentials from environment variables, such as `litellm`, get them from the environment Claude Code passes to the status line command.

`-source` also works with `-json`, but it queries the provider on every run. Use it for one-off checks rather than status lines.

## Copilot overage

For legacy premium request billing, sign in to the GitHub CLI (`gh`). If you use CodexBar, choose the same account in both tools. Reading personal billing history requires the `user` scope. Set your monthly budget in USD once, then update it whenever you change the budget on GitHub.

```sh
ai-pace -budget 12
```

This setting only affects the local display. It carries over each month. Changing it rescales the usage bar while keeping the pace marker in place. A zero budget hides the percentage.

ai-pace calculates spending from the overage count reported by the undocumented `copilot_internal/user` endpoint at $0.04 per additional request. The first paid entry in the current UTC month’s billing report approximates when overage began. The period ends at the start of the next UTC month. If the start is unknown, the marker is omitted. Zero spending hides the row.

If the endpoint is unavailable, the usage counts disagree, or your plan uses token billing, you can enter the current month's cumulative spend manually.

```sh
ai-pace -spent 4.80
```

Automatic spending data takes precedence. Manual spending expires at the start of the next UTC month.

## Jev credits

CodexBar supplies the USD balance. When a single credit matches that balance, the bar shows the share consumed from the grant. Calendar-month spending can cover a different period. The expiry label has no exact timestamp or grant start, so there is no pace marker. Multiple or unrecognized credits show the balance alone. JSON includes `balance` and, when available, the display label `credit_expiry`.

## LiteLLM budget

Use this source when your tools bill through a LiteLLM proxy and share one spend budget, for example API-key setups where Claude Code and Codex draw on the same daily allowance. Nothing about your proxy is built in, so every value comes from `config.toml`.

```toml
sources = ["litellm"]

[litellm]
base_url = "https://gateway.example.com"
token_env = "MY_LITELLM_KEY"
period_budget_usd = 50
period_hours = 24
```

- `base_url` and `token_env` are required. `token_env` names the environment variable that holds the virtual key. The key itself never goes in the file. Plain `http` is accepted only for loopback addresses.
- ai-pace reads `GET /key/info` and uses `spend` and `max_budget`.
- Without `period_budget_usd`, the row shows `spend` against `max_budget` and has no pace marker.
- With `period_budget_usd`, usage is the period allowance minus the remaining budget (`max_budget - spend`). This fits proxies that raise `max_budget` at each reset. `period_hours` defaults to 24.
- The reset time is not reported, so ai-pace learns it. When `max_budget` rises, it stores that time in `litellm.json` as the period start. The estimate is the time of your first refresh after the reset, so it can lag if you check rarely. Until a reset has been observed, the row has no marker or countdown. Later periods are assumed to repeat every `period_hours`.
- A manual top-up of `max_budget` in the middle of a period looks like a reset.

## Configuration

After confirmation, setup writes `~/.config/ai-pace/config.toml`. You can edit it directly using the following example as a starting point.

```toml
[display]
width = 22
providers = []

[copilot]
monthly_budget_usd = 12
```

- `width` accepts 5–80. The `-width` flag overrides it for one run.
- An empty `providers` list shows all enabled providers. Use `["codex", "copilot"]` to show just those two.
- `-budget` rewrites the TOML file and removes comments.

The same directory holds manual spending in `manual.json` and cached usage and billing start times in `usage.json`. On migration, ai-pace reads the legacy `copilot.json` once and leaves the original file in place.

## Windows

From a checkout in PowerShell, build the native executable with Go. Use setup to choose [direct sources](#sources).

```powershell
go build -o ai-pace.exe .
.\ai-pace.exe setup
.\ai-pace.exe -refresh
.\ai-pace.exe -cached
go install .
```

For installation, put the Go bin directory on PATH (normally `%USERPROFILE%\go\bin`). Settings and cache files live in `%USERPROFILE%\.config\ai-pace`. Use Windows Terminal for Unicode bars. If Windows cannot find `agy` on PATH, ai-pace also checks `%LOCALAPPDATA%\agy\bin\agy.exe` and `%USERPROFILE%\AppData\Local\agy\bin\agy.exe`. Run `agy login --status` to check sign-in. On Windows, ai-pace disables the [periodic auto-update check](https://antigravity.google/docs/cli/troubleshooting/) only for its `agy usage --json` process to avoid a flashing console. Running `agy` directly still uses your own update settings.
