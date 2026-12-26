+++
title = "Transactional"
weight = 250
extra.toc_depth = 2
+++

{% raw %}
# API / Transactional

Allows sending transactional messages to one or more subscribers via a preconfigured [transactional template](@/docs/templating.md#transactional-templates).

## POST /api/tx {#post-apitx}

This example sends template `2` to one subscriber. Use `{{ .Tx.Data.order_id }}` in the template to display the order number.

### Example request {#example}

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/tx' \
    -H 'Content-Type: application/json' \
    --data '{
        "subscriber_email": "user@test.com",
        "template_id": 2,
        "data": {"order_id": "1234", "date": "2022-07-30", "items": [1, 2, 3]},
        "content_type": "html"
    }'
```

### Example response

```json
{
    "data": true
}
```

### Parameters

| Name                | Type     | Required | Description                                                          |
| ------------------- | -------- | -------- | -------------------------------------------------------------------- |
| `subscriber_email`  | string   | No       | Email of the subscriber. Can substitute with `subscriber_id`.        |
| `subscriber_id`     | number   | No       | Subscriber's ID can substitute with `subscriber_email`.              |
| `subscriber_emails` | string[] | No       | Multiple subscriber emails as alternative to `subscriber_email`.     |
| `subscriber_ids`    | number[] | No       | Multiple subscriber IDs as an alternative to `subscriber_id`.        |
| `subscriber_mode`   | string   | No       | Subscriber lookup mode: `default`, `fallback`, or `external`.        |
| `template_id`       | number   | Yes      | ID of the transactional template to be used for the message.         |
| `from_email`        | string   | No       | Optional sender email.                                               |
| `subject`           | string   | No       | Optional subject. If empty, the subject defined on the template is used. |
| `data`              | JSON     | No       | Optional nested JSON map. Available in the template as `{{ .Tx.Data }}`. |
| `headers`           | JSON[]   | No       | Optional array of email headers.                                     |
| `messenger`         | string   | No       | Messenger to send the message. Default is `email`.                   |
| `content_type`      | string   | No       | Email format options include `html`, `markdown`, and `plain`.        |
| `altbody`           | string   | No       | Optional alternate plaintext body for multipart HTML emails.         |

### Subscriber modes

The `subscriber_mode` parameter controls how the recipients (subscribers or non-subscriber recipients) are resolved.

Referring to an existing subscriber in the DB requires either `subscribers:get` (via list permissions) or `subscribers:get_all`. `external` mode does not require these permissions.

| Mode       | Recipient lookup                                                     |
| ---------- | -------------------------------------------------------------------- |
| `default` | Recipients must exist as subscribers in the database. |
| `fallback` | Only accepts `subscriber_emails` and looks up subscribers in the database. If not found, sends the message to the e-mail anyway. |
| `external` | Sends to the given `subscriber_emails` without subscriber lookup in the database. |

In the template, apart from `{{ .Subscriber.Email }}`, other subscriber fields such as `.Name` will be empty for recipients without a lookup result. Use `{{ .Tx.Data.name }}` instead.

### Example with external mode

Send to arbitrary e-mail addresses without requiring them to be subscribers:

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/tx' \
    -H 'Content-Type: application/json' \
    --data '{
        "subscriber_mode": "external",
        "subscriber_emails": ["recipient@example.com"],
        "template_id": 2,
        "data": {"name": "John", "order_id": "1234"},
        "content_type": "html"
    }'
```

In the template, use `{{ .Tx.Data.name }}`, `{{ .Tx.Data.order_id }}`, etc. to access the data.

---

## File attachments

To include file attachments in a transactional message, use the `multipart/form-data` Content-Type. Use `data` param for the parameters described above as a JSON object. Include any number of attachments via the `file` param.

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/tx' \
    -F 'data={"subscriber_email":"user@test.com","template_id":4}' \
    -F 'file=@/path/to/attachment.pdf' \
    -F 'file=@/path/to/attachment2.pdf'
```

{% endraw %}
