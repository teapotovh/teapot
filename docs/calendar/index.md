---
{"title": "Calendar", "description": "Connect a calendar client with CalDAV.", "createdAt": "2026-12-12T00:00:00Z"}
---

# Calendar

Calendar stores your events and tasks on Teapot. Use a calendar client that
supports CalDAV to open and change your calendars. CalDAV is a protocol that
calendar clients use to read and write calendars.

All Teapot users can use Calendar. Calendar has no web page; open the address in
a calendar client.

## Client Settings

| Setting | Value |
| --- | --- |
| Server | `calendar.teapot.ovh` |
| Port | `443` |
| Path | `/` |
| Security | HTTPS with Basic authentication |
| Username | Your Teapot username |
| Password | Your Teapot password |

Use the full address [https://calendar.teapot.ovh/](https://calendar.teapot.ovh/)
in your client. Select CalDAV as the account type.

Some clients ask for the address of the server. Other clients ask for the
address of one calendar. In both cases, use the account address above. The
client finds your calendars and their addresses.

## Add a Calendar

After you connect, add calendars in your client. You can create more than one
calendar.

If your client cannot create calendars, use this command. Replace `user` with
your Teapot username and `work` with the calendar name:

```sh
curl -i -u user -X MKCALENDAR \
  -H "Content-Type: application/xml" \
  --data-binary '<?xml version="1.0" encoding="utf-8" ?>
<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
  <D:set>
    <D:prop>
      <D:displayname>Work</D:displayname>
    </D:prop>
  </D:set>
</C:mkcalendar>' \
  https://calendar.teapot.ovh/user/calendars/work/
```

The command asks for your Teapot password. A `201 Created` response means the
calendar exists. Change the display name in the request body if you need
another name.

## Security

Calendar uses HTTPS and Basic authentication. Your Teapot password protects
your calendars; a client must send it with each request. Change the saved
password in your client after you change it in
[Kontakte](../kontakte/index.md).

## Common Problems

| Problem | Fix |
| --- | --- |
| You cannot log in. | Check your username and password in [Kontakte](../kontakte/index.md). |
| The client cannot find your calendars. | Select CalDAV and enter the full account address. |
| Your client sends an old password. | Change the saved password to your current Teapot password. |
