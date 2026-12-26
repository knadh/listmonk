+++
title = "Bounce processing"
weight = 90
+++

# Bounce processing

Enable bounce processing in **Settings → Bounces**. POP3 bounce scanning and APIs only become available once the setting is enabled.

- If your SMTP provider sends events, [configure a webhook](#external-webhooks).
- If you receive delivery failures by e-mail, [connect a POP3 mailbox](#pop3-bounce-mailbox).
- If you process mail logs or other data yourself, [report bounces via the API](#webhook-api).

## POP3 bounce mailbox

<div role="alert" data-variant="warning" class="flex-col gap-1 mb-4">
  <strong>Use a dedicated mailbox</strong>

Do not use a primary POP3 inbox as the bounce mailbox. Create a dedicated mailbox specifically for bounces. listmonk downloads e-mails in the configured mailbox and deletes them from the mailbox after processing.

</div>

1. Configure the bounce mailbox in **Settings → Bounces**.
2. Either the "From" e-mail that is set on a campaign (or in settings) should have a POP3 mailbox behind it to receive bounce e-mails, or you should configure a dedicated POP3 mailbox and add that address as the `Return-Path` (envelope sender) header in **Settings → SMTP → Custom headers** box. For example:

```json
[
    {"Return-Path": "your-bounce-inbox@site.com"}
]
```

Some mail servers may also return the bounce to the `Reply-To` address, which can also be added to the header settings.

### Bounce classification

listmonk applies a series of heuristics looking for keywords in the bounced mail body to guess if it is a 'soft' bounce or a 'hard' bounce. For instance, 4.x.x and 5.x.x error status codes, common strings such as "mailbox not found" etc.

Content/media errors (`5.6.x`, including SMTPUTF8 failures) are treated as 'soft' to avoid blocklisting recipients by default for message compatibility issues. If none of the heuristics match, then the bounce mail is considered to be 'soft' by default.

## Webhook API

The bounce webhook API can be used to record bounce events with custom scripting. This could be by reading a mailbox, a database, or mail server logs.

Send a `POST` request to `/webhooks/bounce` for each event. Identify the subscriber by e-mail or UUID.

```shell
curl -u 'api_user:token' 'http://localhost:9000/webhooks/bounce' \
    -H 'Content-Type: application/json' \
    --data '{
        "email": "user1@mail.com",
        "campaign_uuid": "9f86b50d-5711-41c8-ab03-bc91c43d711b",
        "source": "api",
        "type": "hard",
        "meta": "{\"additional\": \"info\"}"
    }'
```

| Field | Required | Value |
| --- | --- | --- |
| `subscriber_uuid` | Unless `email` is set | Subscriber UUID. |
| `email` | Unless `subscriber_uuid` is set | Subscriber e-mail address. |
| `source` | Yes | Name of the source, such as `api` or `my_script`. |
| `type` | Yes | `hard` or `soft`. |
| `campaign_uuid` | No | UUID of the campaign that bounced. |
| `meta` | No | Escaped JSON string with additional metadata. |

## External webhooks

listmonk supports receiving bounce webhook events from the following SMTP providers. Enable **Bounce webhooks** and your provider under **Settings → Bounces**. In your provider's dashboard, append the path below to your public listmonk URL.

| Provider | Webhook path |
| --- | --- |
| [Amazon SES](#amazon-simple-email-service-ses) | `/webhooks/service/ses` |
| [Azure Communication Services](https://learn.microsoft.com/en-us/azure/event-grid/communication-services-email-events) | `/webhooks/service/azure` |
| [Twilio SendGrid (signed events)](https://docs.sendgrid.com/for-developers/tracking-events/getting-started-event-webhook-security-features) | `/webhooks/service/sendgrid` |
| [Postmark](https://postmarkapp.com/developer/webhooks/webhooks-overview) | `/webhooks/service/postmark` |
| [Forward Email](https://forwardemail.net/en/faq#do-you-support-bounce-webhooks) | `/webhooks/service/forwardemail` |
| [Lettermint](https://lettermint.co/knowledge-base/guides/send-newsletter-with-listmonk) | `/webhooks/service/lettermint` |

## Amazon Simple Email Service (SES)

If using SES as your SMTP provider, automatic bounce processing is the recommended way to maintain your [sender reputation](https://docs.aws.amazon.com/ses/latest/dg/monitor-sender-reputation.html). The settings below are based on Amazon's [recommendations](https://docs.aws.amazon.com/ses/latest/dg/send-email-concepts-deliverability.html). Please note that your sending domain must be verified in SES before proceeding.

### Configure listmonk

Under **Settings → Bounces**, enable bounce processing, bounce webhooks and SES. Set the action to take when a subscriber reaches each threshold.

| Event | Count | Action |
| --- | --- | --- |
| Soft bounce | 2 | None |
| Hard bounce | 1 | Blocklist |
| Complaint | 1 | Blocklist |

### Connect SES through SNS

1. In the AWS console, go to [Simple Notification Service](https://console.aws.amazon.com/sns/) and create a new topic with the following settings:
    - Type: `Standard`
    - Name: `ses-bounces` (or any other name)
2. Copy the topic ARN into "Allowed SNS topic ARNs" in listmonk bounce settings (one ARN per line) and save before creating the subscription.

3. Create a new subscription to that topic with the following settings:
    - Protocol: `HTTPS`
    - Endpoint: `https://listmonk.yoursite.com/webhooks/service/ses`
    - Enable raw message delivery: `Disabled` (unchecked)
4. SNS will then make a request to your listmonk instance to confirm the subscription. After a page refresh, the subscription should have a status of "Confirmed". If not, your endpoint may be incorrect or not publicly accessible.
5. In the AWS console, go to [Simple Email Service](https://console.aws.amazon.com/ses/) and click "Identities" in the left sidebar.
6. Click your domain and go to the "Notifications" tab.
7. Next to "Feedback notifications", click "Edit".
8. For both "Bounce feedback" and "Complaint feedback", use the following settings:
    - SNS topic: `ses-bounces` (or whatever you named it)
    - Include original email headers: `Enabled` (checked)
9. Repeat steps 6-8 for any `Email address` identities you send from using listmonk

### Test delivery

Bounce processing should now be working. You can test it with [SES simulator addresses](https://docs.aws.amazon.com/ses/latest/dg/send-an-email-from-console.html#send-email-simulator). Add them as subscribers, send them campaign previews, and ensure that the appropriate action was taken after the configured bounce count was reached.

- Soft bounce — `ooto@simulator.amazonses.com`
- Hard bounce — `bounce@simulator.amazonses.com`
- Complaint — `complaint@simulator.amazonses.com`

You can optionally [disable email feedback forwarding](https://docs.aws.amazon.com/ses/latest/dg/monitor-sending-activity-using-notifications-email.html#monitor-sending-activity-using-notifications-email-disabling).

## Azure Communication Services (ACS)

If you use Azure Communication Services Email, listmonk can receive delivery report events from Azure Event Grid and turn them into bounces.

1. In listmonk settings, go to "Bounces" and configure:
    - Enable bounce processing: `Enabled`
    - Enable bounce webhooks: `Enabled`
    - Enable Azure ACS: `Enabled`
    - Set `Azure Event Grid Shared Secret`.
    - Optional: set `Azure Shared Secret Header Name` if you want listmonk to read the secret from a header (defaults to `X-Listmonk-Webhook-Secret`).
2. In listmonk settings, go to "SMTP" and use the `Azure ACS` quick preset to fill SMTP defaults.
3. In Azure, create an Event Grid subscription for your ACS Email events with:
    - Endpoint type: `Web Hook`
    - Endpoint URL: `https://listmonk.yoursite.com/webhooks/service/azure`
      - If using query-param auth, append `?code=<your-shared-secret>`.
      - If using header auth, configure Event Grid to include the same secret in the header name configured in listmonk.
4. During subscription creation, Event Grid sends a subscription validation event. listmonk automatically returns `validationResponse` for this handshake.
5. Subscribe to `Microsoft.Communication.EmailDeliveryReportReceived` events. listmonk maps relevant statuses to bounce records.
6. Send test mail and verify bounces in listmonk.

## Exporting bounces

Bounces can be exported via the [JSON API](@/docs/apis/bounces.md#get-apibounces):

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/bounces'
```

Or by querying the database directly:

```sql
SELECT bounces.created_at,
    bounces.subscriber_id,
    subscribers.uuid AS subscriber_uuid,
    subscribers.email AS email
FROM bounces
LEFT JOIN subscribers ON (subscribers.id = bounces.subscriber_id)
ORDER BY bounces.created_at DESC LIMIT 1000;
```
