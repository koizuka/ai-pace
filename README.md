# ai-pace

See your AI subscription usage in one terminal view. Each row shows a quota from [CodexBar](https://github.com/steipete/CodexBar) and a pace marker that helps you spot which limits you might hit before the next reset.

## Example

Sample output with fictional usage data, shown without color.

```text
Codex       5h             ███████░░░░░░┃░░░░░░░░░   32% 2h00m
            7d             █████████████┃███░░░░░░   73% 3d00h
Claude      5h             █████████┃█████░░░░░░░░   65% 3h00m
            7d             █████░░░░░┃░░░░░░░░░░░░   23% 3d16h
Antigravity Gemini 5h      ██░░░░░░░┃░░░░░░░░░░░░░   10% 2h57m
Copilot     Monthly        █████████┃█████████████  100% 18d09h
            Extra          ████┃█████░░░░░░░░░░░░░   40% $4.80/$12.00
```

`█` shows usage, `░` shows the remaining allowance, and `┃` marks the fraction of the current period that has elapsed. The percentage is the share used. The last column shows time until reset.

- **Codex 5h** has used 32% of its allowance with 60% of the period elapsed. The green bar ends before the marker, so there's room to spare.
- **Claude 5h** has used 65% in the first two hours (40%). The red bar crosses the marker. At this rate, the allowance will run out before reset.

Rows without enough timing data omit the marker. Copilot’s **Extra** row shows spending against the monthly budget in place of a countdown. Its marker starts at the first paid billing record.

## Build and run

Install Go (see [go.mod](go.mod) for the version) and make sure `codexbar` is on your PATH. Enable the providers you want in CodexBar, then run these commands from the repository root.

```sh
go build -o ai-pace .
./ai-pace
```

Each run requests fresh data. If a previous result is available, ai-pace waits up to three seconds before showing it and continuing the refresh in the background. Run again to see the updated values. The first run waits for the fetch to finish.

| Command | Behavior |
| --- | --- |
| `./ai-pace -cached` | Read the last saved result immediately without network access. |
| `./ai-pace -refresh` | Wait for a fresh result. |
| `./ai-pace -width 16 -plain` | Use a narrower bar and disable color for this run. |
| `./ai-pace -input FILE` | Read a saved `codexbar usage --json` file. Keep raw exports private because they may contain personal data. |

The header shows `fresh` for a new result, `cache` for saved data, or `file` for an imported snapshot. `updating` means a refresh is running. `refresh failed` means the last attempt failed. `oldest` is the age of the oldest displayed sample. Pace markers are recalculated at display time, even for cached data.

## Copilot overage

For legacy premium request billing, sign in to the same GitHub account in CodexBar and the GitHub CLI (`gh`). Reading personal billing history requires the `user` scope. Set your monthly budget in USD once, then update it whenever you change the budget on GitHub.

```sh
./ai-pace -budget 12
```

This setting only affects the local display. It carries over each month. Changing it rescales the usage bar while keeping the pace marker in place. A zero budget hides the percentage.

ai-pace calculates spending from the overage count reported by the undocumented `copilot_internal/user` endpoint at $0.04 per additional request. The first paid entry in the current UTC month’s billing report approximates when overage began. The period ends at the start of the next UTC month. If the start is unknown, the marker is omitted. Zero spending hides the row.

If the endpoint is unavailable, the usage counts disagree, or your plan uses token billing, you can enter the current month's cumulative spend manually.

```sh
./ai-pace -spent 4.80
```

Automatic spending data takes precedence. Manual spending expires at the start of the next UTC month.

## Configuration

On first run, ai-pace creates `~/.config/ai-pace/config.toml`. You can edit it directly using the following example as a starting point.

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
