---
{"title": "Connect with SFTP", "description": "Connect to your files with an SFTP client.", "createdAt": "2026-12-12T00:00:00Z"}
---

# Connect with SFTP

SFTP gives you access to your files as a remote folder over SSH. Use these
settings:

| Setting | Value |
| --- | --- |
| Server | `sftp.files.teapot.ovh` |
| Port | `3022` |
| Protocol | SFTP |
| Username | Your Teapot username |
| Authentication | SSH public key |

SFTP accepts only SSH public keys. It does not accept passwords. Add your
public key in [Edit Your Details](../kontakte/details.md) before you connect.

The server does not provide a shell. Use SFTP or SSHFS.

## Linux Clients

Install an SFTP client with the package manager of your distribution. The
[Arch Wiki SCP and SFTP page](https://wiki.archlinux.org/title/SCP_and_SFTP)
lists client examples. The
[Arch Wiki OpenSSH page](https://wiki.archlinux.org/title/OpenSSH) explains SSH
keys and client configuration.

If OpenSSH is installed, use the `sftp` program:

```sh
sftp -P 3022 user@sftp.files.teapot.ovh
```

The program uses your default SSH key. If you use another key, add `-i` with
the path to the key. The first connection may ask you to accept the host key.

You can also add the settings to `~/.ssh/config`:

```sh
Host teapot-files
    HostName sftp.files.teapot.ovh
    Port 3022
    User user
```

Then connect with `sftp teapot-files`.

After you connect, you can use the usual SFTP commands:

```sh
ls
put local.txt
get remote.txt
mkdir archive
rename old.txt new.txt
rm old.txt
exit
```

A file manager that supports SFTP can use the same settings. Select SFTP as
the protocol, enter the server, the port, and your Teapot username. Examples
are GNOME Files, Dolphin, Thunar, and FileZilla.

To mount the files as a local folder, use SSHFS:

```sh
mkdir -p ~/teapot
sshfs -p 3022 user@sftp.files.teapot.ovh: ~/teapot
```

To unmount the folder, run `fusermount -u ~/teapot`. The
[Arch Wiki SSHFS page](https://wiki.archlinux.org/title/SSHFS) shows more mount
options.

## Limits

Each account has 8 GiB of storage. The 64 MiB upload limit of the web view does
not apply to SFTP.

## Common Problems

- The server rejects your key: add your SSH public key in Kontakte, and use the
  matching private key.
- The connection is refused: check the server name and port `3022`.
- A file operation fails: check that you are below the 8 GiB quota.
- The connection closes immediately: use an SFTP client, not a shell.
