# Security

## Reporting a vulnerability

Use **Report a vulnerability** in the [Security tab](https://github.com/itsneel/hooklens/security) if available. If private reporting is unavailable, open a [new issue](https://github.com/itsneel/hooklens/issues/new) titled “Private security contact requested” and ask the maintainer for a private channel. Leave out technical details and affected deployment addresses until you have a private channel.

Privately include the affected version or commit, impact, and a minimal example using synthetic requests. Remove real URLs, tokens, cookies, inbox keys and identifying data. Please coordinate publication with the maintainer.

## Running Hooklens

- Use test data. Request bodies, headers and query strings may remain visible in the inbox and exported JSON.
- Keep the dashboard and `/api` private. If external senders need access, expose the receiving path `/h/` through an HTTPS proxy and configure authentication on the relevant tab.
- Protect browser storage and the server's authentication directory. A missing policy means the endpoint accepts requests without credentials. Keep the same storage mounted across deployments.
- Closing a tab leaves its receiving endpoint active. Clearing the request list does not erase exported files.
