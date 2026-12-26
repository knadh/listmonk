+++
title = "Archives"
weight = 110
+++

# Archives

A global public archive is maintained on the public web interface.

## Publish a campaign

1. The archive can be enabled under **Settings → General → Enable public mailing list archive**.
2. To make a campaign available in the public archive (provided it has been enabled in the settings as described above), enable the option **Publish to public archive** under **Campaigns → Archive**.

## Archive and feed URLs

The global archive RSS feed is available at `/archive.xml`. Each public list also has its own archive and RSS feed.

| Resource | Path |
| --- | --- |
| Global archive | `/archive` |
| Global RSS feed | `/archive.xml` |
| Public list archive | `/archive/list/<list-uuid>` |
| Public list RSS feed | `/archive/list/<list-uuid>.xml` |

## Personalised campaigns

When using template variables that depend on subscriber data (such as any template variable referencing `.Subscriber`), such data must be supplied as **Campaign metadata**, which is a JSON object that will be used in place of `.Subscriber` when rendering the archive template and content.

When individual subscriber tracking is enabled, `TrackLink` requires that a UUID of an existing subscriber is provided as part of the campaign metadata. Any clicks on a `TrackLink` from the archived campaign will be counted towards that subscriber.

As an example:

```json
{
  "UUID": "5a837423-a186-5623-9a87-82691cbe3631",
  "email": "example@example.com",
  "name": "Reader",
  "attribs": {}
}
```

![Campaign metadata for an archived campaign](/docs/images/archived-campaign-metadata.png)
