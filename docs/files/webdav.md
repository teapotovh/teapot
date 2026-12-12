---
{"title": "Connect with WebDAV", "description": "Mount your files with a WebDAV client.", "createdAt": "2026-12-12T00:00:00Z"}
---

# Connect with WebDAV

WebDAV lets a file manager or a command-line tool use your files as a remote
folder. Use these settings:

| Setting | Value |
| --- | --- |
| Server | `files.teapot.ovh` |
| Port | `443` |
| Path | `/dav/` |
| Security | HTTPS with Basic authentication |
| Username | Your Teapot username |
| Password | Your Teapot password |

Use the full address [https://files.teapot.ovh/dav/](https://files.teapot.ovh/dav/)
in your client. The web view uses the root path, not the `/dav/` path.

## Linux Clients

Install a WebDAV client with the package manager of your distribution. The
[Arch Wiki WebDAV page](https://wiki.archlinux.org/title/WebDAV) lists
software examples, including Nautilus, Dolphin, Thunar, rclone, and Cadaver.

- File manager: connect to the full address. Some file managers use the
  `davs://` prefix for HTTPS.

- rclone: select WebDAV as the storage type. Set the URL to the full address,
  set the vendor to Other, and enter your Teapot username and password.

- Cadaver: open a session from a terminal:

  ```sh
  cadaver https://files.teapot.ovh/dav/
  ```

  Enter your Teapot username and password when the program asks for them.

To mount the files as a local folder, use `davfs2` with the full address. The
[Arch Wiki Davfs2 page](https://wiki.archlinux.org/title/Davfs2) shows the
mount command and the credential file format.

## Limits

Each account has 8 GiB of storage. The 64 MiB upload limit of the web view does
not apply to WebDAV.

## Common Problems

- The client rejects your credentials: check your Teapot username and
  password.
- The client cannot find the folder: use the `/dav/` path.
- A write fails: check that you are below the 8 GiB quota.
