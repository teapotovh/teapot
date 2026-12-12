---
{"title": "Files", "description": "Store, organize, and download your personal files.", "createdAt": "2026-12-12T00:00:00Z"}
---

# Files

Files stores the personal files of your Teapot account. You can use it to
upload, organize, and download files.

All Teapot users can use Files. Your files are private to your account.

## Access Methods

| Method | Address | Authentication |
| --- | --- | --- |
| Web view | [files.teapot.ovh](https://files.teapot.ovh) | Teapot username and password |
| WebDAV | [https://files.teapot.ovh/dav/](https://files.teapot.ovh/dav/) | Teapot username and password |
| SFTP | `sftp.files.teapot.ovh`, port `3022` | Teapot username and SSH public key |

Use these pages for more details:

- [Use the Web View](web.md)
- [Connect with WebDAV](webdav.md)
- [Connect with SFTP](sftp.md)

## Limits

Each account has 8 GiB of storage. The web view accepts at most 64 MiB in one
upload. The web limit does not apply to WebDAV or SFTP.

## Common Problems

| Problem | Fix |
| --- | --- |
| You cannot log in. | Check your username and password in [Kontakte](../kontakte/index.md). |
| SFTP rejects your key. | Add your SSH public key in [Kontakte](../kontakte/details.md). |
| An upload is too large. | Use WebDAV or SFTP for larger files. |
| You cannot save a file. | Check that you are below the 8 GiB quota. |
