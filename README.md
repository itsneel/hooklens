# Hooklens

A self-hosted webhook inbox in one Go binary. Copy a URL, send events, and inspect JSON, raw text, headers and query parameters as they arrive.

![Hooklens inspecting a sample order](preview.png)

## Run

Download the matching [release binary](https://github.com/itsneel/hooklens/releases/latest) and verify it against SHA256SUMS. For example, on Apple Silicon:

```sh
chmod +x hooklens-darwin-arm64
./hooklens-darwin-arm64
```

Or run from source with Go 1.27.3:

```sh
make run
```

Without Make, run `HOOKLENS_ADDR=127.0.0.1:8080 go run ./server`. Open [localhost:8080](http://localhost:8080) and click **Send test**. Use **Copy URL** to configure a sender. For external providers, serve Hooklens through an HTTPS reverse proxy or tunnel and open the dashboard through that address before copying the URL.

## Webhook tabs and authentication

Choose **+** to create up to eight tabs in this browser. Each tab has its own URL, requests and authentication settings. Hook 1 keeps your original URL. The sun or moon button switches themes. Hooklens remembers your tabs and theme across reloads.

Use the pencil on the active tab to rename it and **×** to close it. Closing a tab only hides it in this browser. Its receiving URL stays active. The curved arrow reopens the most recently closed live tab when there is space. Closing the last live tab creates a new one.

**Import** opens a Hooklens JSON export in a temporary archive view. You can inspect requests, rename or close tabs, and export an updated copy. The file stays in the browser. No requests are replayed. **Back to live** or a reload returns to your original tabs. The export does not contain the keys required to restore live access in another browser.

**Export all** downloads one JSON file grouped by tab, including empty tabs. It includes all requests still in memory, with timestamps, headers, URLs and bodies. UTF-8 bodies are text and binary bodies are Base64. Browser inbox keys and authentication settings are excluded. Treat the file as sensitive. If requests expire during export, retry to take a fresh snapshot.

Click **No Auth** above the URL to configure the selected endpoint. New and existing URLs start with **No Auth**. Click **Save** to apply a change immediately. Select **No Auth** and save to remove protection.

| Method | What the sender supplies |
| --- | --- |
| No Auth | No credentials |
| Basic Auth | HTTP Basic username and password |
| Bearer token | `Authorization: Bearer <token>` |
| API key | `X-API-Key: <key>` |
| HMAC-SHA256 | `X-Signature-256: sha256=<lowercase hex>` computed over the exact body bytes with the UTF-8 signing secret |

Use long, random credentials and HTTPS outside localhost. Invalid credentials return 401 and the request is discarded. Hooklens redacts the configured authentication header in captured requests. HMAC verifies the body only and does not prevent replay. **Send test** remembers credentials in page memory and prompts again after a reload. Browser signing requires HTTPS or localhost.

## Docker

The multi-stage Dockerfile runs tests and packages the static binary in a non-root scratch image. To run an already built image:

```sh
docker run --rm -v hooklens-auth:/auth -p 127.0.0.1:8080:8080 hooklens:latest
```

### Remote image builds

The Docker Make targets run over SSH on a dedicated build Mac. Set the SSH destination and expected hostname in a local, untracked `.make.local` file. Replace both example values with the verified host details.

```make
BUILD_MAC := user@build-mac.example
BUILD_HOSTNAME := build-mac
```

Run `make docker-check` to check the known SSH host, Docker daemon and default Buildx worker, then `make docker-build`. This loads `hooklens:latest` on that host. The targets stop if verification fails. They require a Linux Docker daemon on the build Mac's default Unix socket. Use `make docker-run`, `make docker-logs` and `make docker-stop` to manage the container. The published port is on the remote host's loopback interface.

## Upgrading to Hooklens

Keep using the same browser origin to retain your inboxes. New configurations use `HOOKLENS_ADDR` and `HOOKLENS_AUTH_DIR`. Existing environment variables and the previous authentication directory remain supported when no new setting or directory takes precedence. When running Docker manually, mount your existing authentication volume at `/auth` instead of creating an empty one. The Make target reuses the previous volume if the new volume does not exist.

## Storage and access

- Authentication settings persist under `hooklens/auth` in the OS user configuration directory. Override with `HOOKLENS_AUTH_DIR`. Reuse the same directory or Docker volume on every run. An empty directory means all URLs default to No Auth. Protect this directory and its backups. Basic passwords use salted PBKDF2, bearer tokens and API keys use SHA-256, and HMAC requires the original signing secret on disk.
- A random key in browser local storage controls reading and clearing your inbox. The receiving URL only accepts deliveries. Keep the browser key private.
- Accepted requests to the generated URL get a 200 JSON response. Bodies over 1 MiB get 413.
- The latest 100 requests across all inboxes live in one process. Restarting clears them. Use one replica. The dashboard checks for updates every 1.5 seconds.
- Headers and bodies can contain secrets. Use test data and restrict access to the service. The server listens on all interfaces on port 8080 by default. Set `HOOKLENS_ADDR=127.0.0.1:8080` for local access only. Restrict `/api` to trusted users at your proxy. Anyone with API access can create new inboxes and write authentication settings.

## Development

The Go server and its tests live in `server/`. The dashboard lives in `ui/`. A small `ui/embed.go` file packages the dashboard into the binary so it can run from any directory.

| Command | Purpose |
| --- | --- |
| `make help` | List every target |
| `make run` | Start the local server |
| `make fmt` | Format Go source |
| `make check` | Check formatting, run vet and race-enabled tests |
| `make build` | Build `./hooklens` with `go build -trimpath -o hooklens ./server` |
| `make ci` | Run checks and build the binary |
| `make package` | Test and package Linux and macOS binaries for amd64 and arm64 in `dist/` with the license and checksums |
| `make verify` | Verify packaged checksums |
| `make clean` | Remove generated binaries and release outputs |

## Community

See the [contribution guide](CONTRIBUTING.md), [code of conduct](CODE_OF_CONDUCT.md), [support guide](SUPPORT.md), [security policy](SECURITY.md) and [changelog](CHANGELOG.md).

Released under the [MIT license](LICENSE).
