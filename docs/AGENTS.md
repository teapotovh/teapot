# Documentation Guide for Agents

This file is for agents that write documentation for Teapot.
The docs generator ignores this file.

## Find the Facts

Read the application code in `cmd/` and `service/`.
Read the deployment files in `deploy/app/`.
Use these files as the source of truth.
Do not describe `deploy/infra/` or other internal systems.

For example:

- `deploy/app/mail` shows mail server names and ports.
- `deploy/app/files` shows SFTP and WebDAV settings.
- `deploy/app/calendar` shows CalDAV settings.
- `deploy/app/kontakte` shows the user portal.

Do not guess. If the code and the deployment files do not show a value, do not
write it.

## Docs Layout

Use one folder for each application in `cmd/`.
Always use a folder, even when the application has only one page.
The folder name must match the application name in the code. For example, use
`kontakte`, not "user portal", when the code name is `kontakte`.

```text
docs/
  index.md
  kontakte/
    index.md
  mail/
    index.md
    imap.md
    smtp.md
    managesieve.md
  files/
    index.md
    sftp.md
    webdav.md
    web.md
```

`index.md` gives an overview of the application and the settings that all parts
share.
Add a detail page for each part that users configure separately.
For files, use separate pages for SFTP, WebDAV, and web pages.
For mail, use separate pages for IMAP, SMTP, and ManageSieve.
If an application has one part, use only `index.md` inside the folder.

Each application folder must answer:

- What does the application do?
- Who can use it?
- How does a user access it?
- How does a user configure a client?
- What are the limits and security rules?
- What are the common problems and fixes?

Use short paragraphs and tables. Put the most important information first.

## Page Format

Each page starts with JSON front matter. The `title` and `createdAt` fields are
required. Add a one-sentence `description` field. Keep it short. The index page
uses it.

```markdown
---
{"title": "Mail", "description": "Configure mail clients.", "createdAt": "2026-12-06T00:00:00Z"}
---

# Mail

Your text starts here.
```

Use relative links between pages. The generator rewrites links that end in
`.md`.

```markdown
See [Files](files.md) for the file service.
```

## Titles

Keep page titles and section titles short. Use no more than 5 words.
Use title case. Capitalize the first letter of each major word.
Keep small words such as "a", "an", "and", "for", "of", "on", "the", and "to"
in lowercase.

## UI Examples

Use a fenced code block with the language `example` and a registered example
name.

````markdown
```example
kontakte-login-recover
```
````

Always build an example instead of a screenshot.
Always use the production code to render the page.
Do not create components or designs that do not exist.
The docs generator renders the example in a browser frame.

## Writing Style

Use simple English. Follow ASD-STE100.
Use clear, natural sentences. Do not make sentences choppy.
Use the active voice and the present tense.
Write to the user as "you".
Use "must" for a requirement. Use "can" for an option.

Use simple words. Avoid jargon when a common word works.
Define a term before you use it.
Start with the task. Put the most important information first.
Use examples with real values. Mark placeholders clearly.
Use a Markdown link for every URL. Do not put a URL in inline code.
State each instruction and fact once. Do not repeat the same step on a page.

Do not use marketing words, jokes, emojis, or filler.
Do not use "simply", "just", "easy", or "obviously".
Do not use phrases such as "It is important to note".
Do not use Unicode characters. Use ASCII only.
Do not use long noun chains. Split them.

## What to Leave Out

- Internal hostnames, cluster names, namespaces, and pod names.
- Database, queue, object storage, and LDAP details.
- Internal IP addresses and secrets.
- Screenshots with real user data.
- Claims that you did not check.

## Client Settings

Use a table to group configuration options that belong together. A table is
easy to scan.
Include these values when they apply:

- Server or host
- Port
- Security or encryption
- Username
- Password or token
- Path or mailbox

Use `teapot.ovh` in examples. Use `user@teapot.ovh` as the example user.
Mark any other placeholder clearly.

## Check Before You Finish

- The page has valid front matter.
- Every link works.
- Every value matches the code or `deploy/`.
- The text uses simple English and ASCII only.
- The page has no internal details.
- Run `bazel run //tools/docs` and open the output.
