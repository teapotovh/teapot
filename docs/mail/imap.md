---
{"title": "Connect with IMAP", "description": "Read your Teapot mail with an IMAP client.", "createdAt": "2026-12-27T00:00:00Z"}
---

# Connect with IMAP

IMAP lets your mail client read your mail from the Teapot server. Your messages
stay on the server, so your mailbox is the same on all your devices. Changes
that you make, such as moving or deleting a message, also change the mailbox on
the server.

Use these settings:

| Setting | Value |
| --- | --- |
| Server | `imap.teapot.ovh` |
| Port | `993` |
| Security | TLS |
| Username | Your Teapot username |
| Password | Your Teapot password |

Choose IMAP in your client. Enter the server name and port `993`, and enable
TLS. Some clients call this option SSL.

The server accepts IMAP connections only on port `993` with TLS. It does not
accept unencrypted IMAP connections.

## Common Problems

| Problem | Fix |
| --- | --- |
| The client cannot connect. | Use port `993` and enable TLS. |
| The client shows a certificate warning. | Set the server name to `imap.teapot.ovh` and enable TLS. |
| You cannot log in. | Use your Teapot username, not your full mail address, and check your password in [Kontakte](../kontakte/index.md). |
| A message is missing from your inbox. | Check the `Junk` and `Sorted` folders. See [Mail](index.md) for the default filters. |
