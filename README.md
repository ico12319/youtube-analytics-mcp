# YouTube Analytics MCP

A read-only [Model Context Protocol](https://modelcontextprotocol.io/) server for creators on **macOS**. Ask an agent to compare uploads, find retention drops, summarize comments or explain subscriber growth. You can also print a JSON report from the terminal.

The server uses the YouTube Data API v3 and YouTube Analytics API v2. Each user signs in with their own Google account. The server discovers the authorized channel and stores the verified ID and credentials in macOS Keychain. No source edits, shared API key or analytics database are required.

**What it can see.** Results can include nonpublic uploads, private statistics and viewer comments. The server cannot post videos, change metadata, reply to comments or access revenue reports. A connected client can send tool results to its model provider. Use a client you trust and treat viewer text as untrusted input.

## 1. Build on a Mac

Install [Go](https://go.dev/dl/) 1.26.4 or newer and the Xcode Command Line Tools for cgo. If you need the Apple tools, run `xcode-select --install` first. The browser sign-in and Keychain implementation currently require macOS.

```sh
git clone https://github.com/ico12319/youtube-analytics-mcp.git
cd youtube-analytics-mcp
mkdir -p bin
CGO_ENABLED=1 go build -o bin/youtube-mcp .
```

## 2. Create your own Google OAuth client

1. Create or select a project in [Google Cloud](https://console.cloud.google.com/). Keep the same project selected throughout.
2. Enable [YouTube Data API v3](https://console.cloud.google.com/apis/library/youtube.googleapis.com) and [YouTube Analytics API](https://console.cloud.google.com/apis/library/youtubeanalytics.googleapis.com).
3. Configure the app name and email under [Google Auth Platform](https://console.cloud.google.com/auth/branding). For personal testing with a Gmail account, choose External and add the channel owner's Google sign-in email under [Audience → Test users](https://console.cloud.google.com/auth/audience). A channel handle is different from a sign-in email.
4. Under [Data Access](https://console.cloud.google.com/auth/scopes), configure the two requested read-only scopes, `youtube.readonly` and `yt-analytics.readonly`. See [Google's reporting permissions](https://developers.google.com/youtube/analytics/reference/reports/query).
5. In [Clients](https://console.cloud.google.com/auth/clients), create an OAuth client of type **Desktop app**. Indicate the AI-agent usage if prompted. Download the JSON and keep it outside this repository. An API key alone cannot authorize private analytics.

See [Google’s desktop authorization guide](https://developers.google.com/youtube/reporting/guides/authorization/installed-apps) for details.

## 3. Authorize the channel

For a single channel, run this once with the path to your downloaded JSON.

```sh
./bin/youtube-mcp auth "$HOME/Downloads/client_secret.json"
```

Select the owner account and then the intended YouTube profile. Approve both read permissions. The desktop flow uses a temporary loopback callback, state verification and PKCE. The terminal prints the verified channel ID when authorization succeeds. The refresh token stays in Keychain. Keep the downloaded JSON private in case you need to repeat sign-in.

**Have multiple channels?** Follow the [channel selection guide](docs/channels.md) to pin each profile before authorization. If Google returns several channels, the server refuses to guess. A successful sign-in without a pin replaces the default profile.

To print a report, choose an inclusive date range in Pacific time. Example dates are illustrative.

```sh
./bin/youtube-mcp report 2026-01-01 2026-01-31
```

This returns the same JSON as `compare_videos`. Match positions in each `rows` entry to `columns`. A channel with insufficient data may have no rows. Recent dates can be incomplete.

## 4. Connect an MCP client

Run one of the following from the repository root. Start a new client session after registration.

**Codex CLI**

```sh
codex mcp add youtube-analytics -- "$PWD/bin/youtube-mcp"
```

**Claude Code**

```sh
claude mcp add --transport stdio youtube-analytics -- "$PWD/bin/youtube-mcp"
```

For another local stdio client, merge this entry into its server configuration. Replace the path with the absolute path to the executable. No credentials belong in this file.

```json
{
  "mcpServers": {
    "youtube-analytics": {
      "command": "/absolute/path/to/youtube-analytics-mcp/bin/youtube-mcp",
      "args": []
    }
  }
}
```

Running the binary without arguments starts the stdio server. It waits for the client and may appear idle. Running it on a Mac requires that Mac to be on and its login Keychain accessible.

## Questions to try

> Show my connected channel name and ID first. Compare my uploads for the last 28 complete days. Include titles, engaged views, watch time and shares. Flag videos that had less time to collect views.

> Compare retention for my two most watched uploads. Which moments should I review in the editor? Separate observations from hypotheses.

> Which traffic sources grew compared with the previous month? Show the two date ranges and point out any missing data.

## Tool reference

Report dates use `start_date` and `end_date` in YYYY-MM-DD format. “Dates + optional video” accepts an optional `video_id` from the connected channel. Pass IDs rather than full URLs.

| Tool | Input | Result |
| --- | --- | --- |
| `get_channel_overview` | None | Channel ID, title and current statistics |
| `list_videos` | Optional `page_token` | Up to 50 uploads per page with titles, dates, durations, visibility and statistics |
| `get_video_comments` | `video_id`, optional `page_token` | Up to 50 top-level comments per page, with likes and reply counts |
| `compare_videos` | Dates only | Up to 200 videos ranked by views. Join to `list_videos` by ID |
| `get_video_analytics` | Dates + optional video | Views, engaged views, watch time, interactions and subscriptions |
| `get_channel_trends` | Dates + optional video | Daily performance |
| `get_subscriber_growth` | Dates + optional video | Daily gains and losses |
| `get_audience_retention` | Dates and one `video_id` | Watch ratio and relative performance by position |
| `get_traffic_sources` | Dates + optional video | Views and watch time by source |
| `get_audience_demographics` | Dates + optional video | Viewer percentage by age group and gender when available |
| `get_countries` | Dates + optional video | Views and watch time by country |

For paginated tools, send the returned `next_page_token` as `page_token` with the same input until the token is empty. Watch ratios can exceed 1 with replays. Subscriptions attributed to individual videos may differ from overall channel growth. See [metric definitions](https://developers.google.com/youtube/analytics/metrics) and [supported channel reports](https://developers.google.com/youtube/analytics/channel_reports). Check YouTube Studio Earn for monetization eligibility.

## Troubleshooting and access removal

See [channels, sign-in errors and revocation](docs/channels.md). Never paste a refresh token or OAuth client file into an issue, a prompt or a public repository.

## Development

```sh
go test -run '^(TestDesktopClient|TestReportInputs|TestToolRegistration|TestSelectChannel)$' .
go vet .
```

The unit tests exercise parsing, report validation, tool registration and channel selection without Google sign-in or Keychain access.

## License

[MIT](LICENSE). Google services require your own account and are subject to API terms and quotas.
