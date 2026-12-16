# Changelog

## Unreleased

- Rename the app to Hooklens. Existing browser inboxes and authentication settings carry over.

- Inspect up to eight webhook inboxes in separate tabs. Rename, close and reopen the most recently closed tab.
- Configure Basic, Bearer, API key or HMAC-SHA256 authentication per webhook. No Auth remains the default.
- Export all tabs as JSON and inspect saved archives in the browser.
- Switch between mandarin light and dark themes.
- Build and test with Make. Server code now lives in `server/` and the embedded dashboard stays in `ui/`.
