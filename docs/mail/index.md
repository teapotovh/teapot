---
{"title": "Mail", "description": "Access your Teapot mailbox with a mail client.", "createdAt": "2026-12-27T00:00:00Z"}
---

# Mail

Mail keeps your messages on the Teapot server and sends your outgoing mail.
There is no web mail page. Use a mail client that supports IMAP and SMTP.

Use your Teapot mail address to receive messages. You can find your address in
[Kontakte](../kontakte/details.md). The examples in this guide use
`user@teapot.ovh`. The server also receives mail for the `cappuccino.ovh`
domain.

To use Mail, your account must have the `mail` access. An administrator can add
or remove this access in [Kontakte](../kontakte/index.md).

## Access Methods

| Method | Server | Port | Security |
| --- | --- | --- | --- |
| Read mail (IMAP) | `imap.teapot.ovh` | `993` | TLS |
| Send mail (SMTP) | `smtp.teapot.ovh` | `587` | STARTTLS |
| Send mail (SMTP) | `smtp.teapot.ovh` | `465` | TLS |
| Filters (ManageSieve) | `managesieve.teapot.ovh` | `4190` | STARTTLS |

Use your Teapot username and your Teapot password for all methods. Do not type
your full mail address as the username.

Read these pages for more details:

- [Connect with IMAP](imap.md)
- [Send Mail with SMTP](smtp.md)
- [Manage Sieve Filters](managesieve.md)

## Client Setup

Some mail clients find these settings automatically when you enter your mail
address. If your client cannot find the settings, enter them from the table
above.

## Limits

A message can be at most 50 MiB. This limit applies to messages that you send,
receive, and upload with IMAP.

## Security

All connections are encrypted and require your Teapot password.

## Default Filters

By default, the server puts messages that it marks as spam in the `Junk`
folder. Mail to a subaddress, such as `user+news@teapot.ovh`, goes to the
`Sorted/News` folder. You can change these rules with
[ManageSieve](managesieve.md).

## Common Problems

| Problem | Fix |
| --- | --- |
| You cannot log in. | Check your username and password in [Kontakte](../kontakte/index.md). |
| You cannot receive mail. | Ask an administrator to add the `mail` access to your account. |
| Your client cannot find the server settings. | Enter the server and port from the table above. |
| A message is too large. | Send or receive a message of at most 50 MiB. |
| A message is not in your inbox. | Check the `Junk` and `Sorted` folders. |
| You cannot send a message. | Use port `587` with STARTTLS or port `465` with TLS, and enable authentication in your client. |
| The client reports a security error. | Select the security option that matches the port. |
