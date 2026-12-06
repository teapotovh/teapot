---
name: Document
description: Write user documentation for a Teapot application.
metadata:
  opencode/autoinvoke: false
---

# Document an application

Read `docs/AGENTS.md` first. Follow it strictly.

## Steps

1. Ask the user which application to document, unless the request names one.
2. Read the application code in `cmd/` and `service/`.
3. Read the deployment files in `deploy/` for the application.
4. Find the user-facing URL, client settings, limits, and security rules.
5. Always use a folder for the application. Write
   `docs/<application>/index.md`. Add detail pages such as `docs/mail/imap.md`
   for parts that users configure separately.
6. Use the JSON front matter from `docs/AGENTS.md`.
7. Run `bazel run //tools/docs` and check the output in `_site`.
8. Check the page against the checklist in `docs/AGENTS.md`.

Do not describe internal infrastructure.
Do not guess values.
