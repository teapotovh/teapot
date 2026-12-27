---
{"title": "Send Mail with SMTP", "description": "Send mail from your Teapot address with an SMTP client.", "createdAt": "2026-12-27T00:00:00Z"}
---

# Send Mail with SMTP

SMTP sends mail from your Teapot address. Enter these settings in your mail
client:

| Setting | Value |
| --- | --- |
| Server | `smtp.teapot.ovh` |
| Port | `587` or `465` |
| Security | STARTTLS on port `587`; TLS on port `465` |
| Username | Your Teapot username |
| Password | Your Teapot password |

Use port `587` with STARTTLS or port `465` with TLS. Choose the security option
in your client that matches the port.

Port `25` is only for mail servers. You cannot use it to send mail from your
mail client. Use port `587` or port `465` instead.

## Sending Rules

- The server requires an encrypted connection.
- Your client must log in with your Teapot username and password.
- Use your own Teapot address in the `From` field. The server rejects mail from
  a different sender.

## Common Problems

| Problem | Fix |
| --- | --- |
| You cannot send a message. | Use port `587` with STARTTLS or port `465` with TLS, and enable authentication. |
| The server rejects your login. | Use your Teapot username, not your full mail address, and check your password in [Kontakte](../kontakte/index.md). |
| The server rejects your sender address. | Use your own Teapot mail address in the `From` field. |
| The server rejects a message as too large. | Send a message of at most 50 MiB. See [Mail](index.md) for the limit. |
| The client cannot connect on port `25`. | Port `25` does not accept mail client logins. Use port `587` or port `465`. |
| The client reports a security error. | Use STARTTLS on port `587` and TLS on port `465`. |
