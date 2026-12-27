---
{"title": "Manage Sieve Filters", "description": "Change the server-side filters for your mail.", "createdAt": "2026-12-27T00:00:00Z"}
---

# Manage Sieve Filters

ManageSieve lets you change the rules that sort your incoming mail on the
server. A filter script tells the server which folder to use for a message.

Use these settings:

| Setting | Value |
| --- | --- |
| Server | `managesieve.teapot.ovh` |
| Port | `4190` |
| Security | STARTTLS |
| Username | Your Teapot username |
| Password | Your Teapot password |

Choose ManageSieve in your client. Enter the server name and port `4190`, and
enable STARTTLS.

Your account starts with a default filter script. The default script moves
spam to the `Junk` folder and sorts messages with a subaddress into `Sorted`
folders. See [Mail](index.md) for the default filters. You can use a ManageSieve
client to change your filter scripts.

## Linux Clients

Install a ManageSieve client with the package manager of your distribution. The
[Arch Wiki Sieve filters page](https://wiki.archlinux.org/title/Sieve_filters)
lists client tools. You can use these examples:

### sieve-connect

Install the `sieve-connect` package. Then run:

```sh
sieve-connect -s managesieve.teapot.ovh -p 4190 -u user
```

Replace `user` with your Teapot username. Enter your Teapot password when the
program asks for it. Type `help` to see the available commands.

The [Arch Wiki sieve-connect section](https://wiki.archlinux.org/title/Sieve_filters#sieve-connect)
shows more examples.

### Sieve Script Editor

Sieve Script Editor is a graphical client. Install
[sieve-app-bin](https://aur.archlinux.org/packages/sieve-app-bin/) from the
AUR. Open the program and enter the settings from the table above.

The [Arch Wiki client tools section](https://wiki.archlinux.org/title/Sieve_filters#Client_tools)
lists this program and other client tools.

## Common Problems

| Problem | Fix |
| --- | --- |
| The client cannot connect. | Use port `4190` and enable STARTTLS. |
| You cannot log in. | Use your Teapot username, not your full mail address, and check your password in [Kontakte](../kontakte/index.md). |
| A filter has no effect. | Check that the script is active in your client. |
| A filtered message is not in your inbox. | Check the folder set by the filter. |
