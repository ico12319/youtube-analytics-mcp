# Channel selection, troubleshooting and disconnecting

## Pin a specific channel

When multiple channels share a Google account, use the channel ID to prevent a sign-in for the wrong profile. Find it in [YouTube advanced settings](https://www.youtube.com/account_advanced) while switched to the right channel. Copy the full 24-character ID beginning with `UC`.

The optional `YOUTUBE_CHANNEL_ID` variable selects a separate Keychain entry. A pin limits access to a channel the Google account actually owns. It cannot grant access to someone else’s analytics.

Replace the example ID and JSON path. Run these commands from the repository root.

```sh
export YOUTUBE_CHANNEL_ID="UCxxxxxxxxxxxxxxxxxxxxxx"
./bin/youtube-mcp auth "$HOME/Downloads/client_secret.json"
./bin/youtube-mcp report 2026-01-01 2026-01-31
```

Keep the same ID in the MCP server environment. A desktop app may not inherit variables from your terminal. For Codex CLI, register a distinct server name for each channel.

```sh
codex mcp add youtube-work --env "YOUTUBE_CHANNEL_ID=$YOUTUBE_CHANNEL_ID" -- "$PWD/bin/youtube-mcp"
```

For clients using JSON, add the variable on that server entry.

```json
{
  "mcpServers": {
    "youtube-work": {
      "command": "/absolute/path/to/youtube-analytics-mcp/bin/youtube-mcp",
      "args": [],
      "env": { "YOUTUBE_CHANNEL_ID": "UCxxxxxxxxxxxxxxxxxxxxxx" }
    }
  }
}
```

Repeat with a different ID and server name for a second channel. Start a new session and check `get_channel_overview` for each one. Changing the ID selects another entry and requires its own authorization. If you previously used the default profile, sign in again with the pin set to create the pinned entry. To select the default again, remove the variable from the server configuration and run `unset YOUTUBE_CHANNEL_ID` in your shell.

## Common issues

| Symptom | Action |
| --- | --- |
| Google says the app is only available to approved testers | In the OAuth client’s project, add the Google sign-in email to [test users](https://console.cloud.google.com/auth/audience). Reopen the auth command. |
| Google did not return the requested channel | Check that the ID belongs to the selected channel, sign in as the owner and choose the matching profile. A failed match does not replace the saved credentials. |
| Sign-in worked last week, but reports now fail | For an external app in Testing, [Google expires these test-user authorizations after seven days](https://support.google.com/cloud/answer/15549945?hl=en). Run auth again with the same profile and restart the client. |
| Sign-in times out | Run auth on the Mac that opens the browser. Complete the loopback redirect within five minutes. |
| 403 after a successful sign-in | Confirm both APIs are enabled in the same project. Check granted scopes, API quotas and channel permissions. |
| Keychain error after rebuilding | Unlock the login Keychain, confirm the executable path and approve the new binary if asked. Use the same profile as during auth. |
| Missing recent or demographic rows | Allow for reporting delay and privacy thresholds. Missing data does not establish zero activity. |
| Client cannot start the tool | Use the absolute binary path, leave arguments empty, and restart the client. Run `auth` separately in a terminal. |

## Disconnect

1. Remove the registered server in the client. For the default examples use `codex mcp remove youtube-analytics` or `claude mcp remove youtube-analytics`. Substitute the name of a pinned server if needed.
2. To revoke the Google grant, review [Google Account connections](https://myaccount.google.com/connections) and remove the app you created. Check which profiles share the grant first.
3. In Keychain Access, search for `local.youtube-analytics-mcp`. Remove only the intended account entry, named `default` or the channel ID. The entry contains the desktop client credentials and refresh token.

Removing a client configuration alone leaves the Google grant and Keychain entry in place.
