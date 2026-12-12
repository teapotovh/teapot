---
{"title": "Static Sites", "description": "Publish a static site from your Files space.", "createdAt": "2026-12-12T00:00:00Z"}
---

# Static Sites

You can publish a static site from your Teapot account. The site uses this
address:

[https://teapot.ovh/~user/](https://teapot.ovh/~user/)

Replace `user` with your Teapot username. The alias
[https://teapot.ovh/@user/](https://teapot.ovh/@user/) also works.

The site is public. It does not use a password.

## Publish a Site

1. [Open your Files space](../files/index.md).
2. Create a folder named `site.teapot.ovh` in the root of your files.
3. Add your site files to this folder. The home page must be `index.html`.
4. Open your site address in a browser.

You can use the [web view](../files/web.md), [WebDAV](../files/webdav.md), or
[SFTP](../files/sftp.md) to upload the files.

For example, this structure serves a home page and an about page:

```text
site.teapot.ovh/
  index.html
  style.css
  about/
    index.html
```

## How Pages Are Served

- A request for a folder serves the `index.html` file in that folder.
- A request for a subfolder without a trailing slash redirects to the path with
  a trailing slash.
- Teapot serves only files. It does not run server-side code.
- Teapot does not show a directory list. Each folder must have an
  `index.html`.
- The server accepts only `GET` and `HEAD` requests.
- HTML files are not cached. Other files can stay in the browser cache for one
  hour.

## Storage and Security

The site is stored in your Files space, so the storage limit of Files applies.
See [Files](../files/index.md) for the storage limit.

Teapot sends a sandbox policy and security headers with each file. Some
browser features can be restricted in the sandbox.

## Common Problems

- The site returns 404: check that the folder is named `site.teapot.ovh` in the
  root of your files, and that it contains `index.html`.
- A subfolder returns 404: check that it contains an `index.html`.
- The browser shows an old file: wait one hour, or add a version to the file
  name or the query string.
- The site does not appear for a new account: wait five minutes for the user
  list to refresh.
