+++
title = "Campaigns"
weight = 220
extra.toc_depth = 2
+++

{% raw %}
# API / Campaigns

[Create a campaign](#post-apicampaigns), [send a test](#post-apicampaignscampaign_idtest) and [change its status](#put-apicampaignscampaign_idstatus) to schedule or start delivery.

| Method | Endpoint                                                                    | Description                               |
| ------ | --------------------------------------------------------------------------- | ----------------------------------------- |
| GET    | [/api/campaigns](#get-apicampaigns)                                         | Retrieve all campaigns.                   |
| GET    | [/api/campaigns/{campaign_id}](#get-apicampaignscampaign_id)                | Retrieve a specific campaign.             |
| GET    | [/api/campaigns/{campaign_id}/preview](#get-apicampaignscampaign_idpreview) | Preview a campaign.                       |
| GET    | [/api/campaigns/running/stats](#get-apicampaignsrunningstats)               | Get statistics for running campaigns.     |
| GET    | [/api/campaigns/analytics/{type}](#get-apicampaignsanalyticstype)           | Retrieve campaign analytics.              |
| POST   | [/api/campaigns](#post-apicampaigns)                                        | Create a new campaign.                    |
| POST   | [/api/campaigns/{campaign_id}/test](#post-apicampaignscampaign_idtest)      | Send a test to selected subscribers.      |
| PUT    | [/api/campaigns/{campaign_id}](#put-apicampaignscampaign_id)                | Update a campaign.                        |
| PUT    | [/api/campaigns/{campaign_id}/status](#put-apicampaignscampaign_idstatus)   | Change status of a campaign.              |
| PUT    | [/api/campaigns/{campaign_id}/archive](#put-apicampaignscampaign_idarchive) | Publish a campaign in the public archive. |
| DELETE | [/api/campaigns/{campaign_id}](#delete-apicampaignscampaign_id)             | Delete a campaign.                        |
| DELETE | [/api/campaigns](#delete-apicampaigns)                                      | Delete multiple campaigns.                |

---

## GET /api/campaigns {#get-apicampaigns}

Retrieve all campaigns.

### Example request

```shell
curl -u 'api_user:token' -G 'http://localhost:9000/api/campaigns' \
    -d 'page=1&per_page=100'
```

### Parameters

| Name       | Type     | Required | Description                                                          |
| ---------- | -------- | -------- | -------------------------------------------------------------------- |
| `order`    | string   | No       | `ASC` for ascending or `DESC` for descending.                        |
| `order_by` | string   | No       | Sort by `name`, `status`, `created_at`, `updated_at`, `started_at` or `send_at`. |
| `query`    | string   | No       | String to filter by campaign name and subject (fulltext and substring). |
| `status`   | string[] | No       | Status to filter campaigns. Repeat in the query for multiple values. |
| `tag`      | string[] | No       | Tag to filter campaigns. Repeat in the query for multiple values.    |
| `page`     | number   | No       | Page number for paginated results.                                   |
| `per_page` | number   | No       | Results per page. Use `all` for all results.                         |
| `no_body`  | boolean  | No       | When set to `true`, returns response without body content.           |

### Example response

```json
{
    "data": {
        "results": [
            {
                "id": 1,
                "created_at": "2020-03-14T17:36:41.29451+01:00",
                "updated_at": "2020-03-14T17:36:41.29451+01:00",
                "views": 0,
                "clicks": 0,
                "lists": [
                    {
                        "id": 1,
                        "name": "Default list"
                    }
                ],
                "started_at": null,
                "to_send": 0,
                "sent": 0,
                "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
                "type": "regular",
                "name": "Test campaign",
                "subject": "Welcome to listmonk",
                "from_email": "No Reply <noreply@yoursite.com>",
                "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
                "body_source": null,
                "send_at": "2020-03-15T17:36:41.293233+01:00",
                "status": "draft",
                "content_type": "richtext",
                "tags": [
                    "test-campaign"
                ],
                "template_id": 1,
                "messenger": "email"
            }
        ],
        "query": "",
        "total": 1,
        "per_page": 20,
        "page": 1
    }
}
```

---

## GET /api/campaigns/{campaign_id} {#get-apicampaignscampaign_id}

Retrieve a specific campaign.

### Parameters

| Name          | Type    | Required | Description                              |
| ------------- | ------- | -------- | ---------------------------------------- |
| `campaign_id` | number  | Yes      | Campaign ID.                             |
| `no_body`     | boolean | No       | When set to `true`, returns response without body content. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/campaigns/1'
```

### Example response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.29451+01:00",
        "updated_at": "2020-03-14T17:36:41.29451+01:00",
        "views": 0,
        "clicks": 0,
        "lists": [
            {
                "id": 1,
                "name": "Default list"
            }
        ],
        "started_at": null,
        "to_send": 0,
        "sent": 0,
        "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Welcome to listmonk",
        "from_email": "No Reply <noreply@yoursite.com>",
        "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
        "body_source": null,
        "send_at": "2020-03-15T17:36:41.293233+01:00",
        "status": "draft",
        "content_type": "richtext",
        "tags": [
            "test-campaign"
        ],
        "template_id": 1,
        "messenger": "email"
    }
}
```

---

## GET /api/campaigns/{campaign_id}/preview {#get-apicampaignscampaign_idpreview}

Preview a specific campaign.

### Parameters

| Name          | Type   | Required | Description             |
| ------------- | ------ | -------- | ----------------------- |
| `campaign_id` | number | Yes      | Campaign ID to preview. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/campaigns/1/preview'
```

### Example response

```html
<h3>Hi John!</h3>
This is a test e-mail campaign. Your second name is Doe and you are from Bengaluru.
```

---

## GET /api/campaigns/running/stats {#get-apicampaignsrunningstats}

Retrieve stats of specified campaigns.

### Parameters

| Name          | Type   | Required | Description                    |
| ------------- | ------ | -------- | ------------------------------ |
| `campaign_id` | number | Yes      | Campaign IDs to get stats for. |

### Example request

```shell
curl -u 'api_user:token' -G 'http://localhost:9000/api/campaigns/running/stats' \
    -d 'campaign_id=1'
```

### Example response

```json
{
    "data": []
}
```

---

## GET /api/campaigns/analytics/{type} {#get-apicampaignsanalyticstype}

Retrieve stats of specified campaigns.

### Parameters

| Name       | Type     | Required | Description                                                          |
| ---------- | -------- | -------- | -------------------------------------------------------------------- |
| `id`       | number[] | Yes      | Campaign IDs to get stats for.                                       |
| `type`     | string   | Yes      | Analytics type: views, links, clicks, bounces.                       |
| `from`     | string   | Yes      | Start value of date range.                                           |
| `to`       | string   | Yes      | End value of date range.                                             |
| `interval` | string   | No       | Interval for views, clicks, and bounces: `hour`, `day`, `week`, or `month`. Default is `day` when empty. |

### Example request

```shell
curl -u 'api_user:token' -G 'http://localhost:9000/api/campaigns/analytics/views' \
    -d 'id=1&from=2024-08-04&to=2024-08-12'
```

### Example response

```json
{
  "data": [
    {
      "campaign_id": 1,
      "count": 10,
      "timestamp": "2024-08-04T00:00:00Z"
    },
    {
      "campaign_id": 1,
      "count": 14,
      "timestamp": "2024-08-08T00:00:00Z"
    },
    {
      "campaign_id": 1,
      "count": 20,
      "timestamp": "2024-08-09T00:00:00Z"
    },
    {
      "campaign_id": 1,
      "count": 21,
      "timestamp": "2024-08-10T00:00:00Z"
    },
    {
      "campaign_id": 1,
      "count": 21,
      "timestamp": "2024-08-11T00:00:00Z"
    }
  ]
}
```

### Example request

```shell
curl -u 'api_user:token' -G 'http://localhost:9000/api/campaigns/analytics/links' \
    -d 'id=1' \
    -d 'from=2024-08-04T18%3A30%3A00.624Z' \
    -d 'to=2024-08-12T18%3A29%3A00.624Z'
```

### Example response

```json
{
  "data": [
    {
      "url": "https://freethebears.org",
      "count": 294
    },
    {
      "url": "https://calmcode.io",
      "count": 278
    },
    {
      "url": "https://climate.nasa.gov",
      "count": 261
    },
    {
      "url": "https://www.storybreathing.com",
      "count": 260
    }
  ]
}
```

---

## POST /api/campaigns {#post-apicampaigns}

Create a new campaign.

### Parameters

| Name           | Type     | Required | Description                                                          |
| -------------- | -------- | -------- | -------------------------------------------------------------------- |
| `name`         | string   | Yes      | Campaign name.                                                       |
| `subject`      | string   | Yes      | Campaign email subject.                                              |
| `lists`        | number[] | Yes      | List IDs to send campaign to.                                        |
| `from_email`   | string   | No       | `From` email in campaign emails. Defaults to value from settings if not provided. |
| `type`         | string   | Yes      | Campaign type: `regular` or `optin`.                                 |
| `content_type` | string   | Yes      | Content type: `richtext`, `html`, `markdown`, `plain`, `visual`.     |
| `body`         | string   | Yes      | Content body of campaign.                                            |
| `body_source`  | string   | No       | If content_type is `visual`, the JSON block source of the body.      |
| `altbody`      | string   | No       | Alternate plain text body for HTML (and richtext) emails.            |
| `send_at`      | string   | No       | Timestamp to schedule campaign. Format: `YYYY-MM-DDTHH:MM:SSZ`.      |
| `messenger`    | string   | No       | `email` or a custom messenger defined in settings. Defaults to `email` if not provided. |
| `template_id`  | number   | No       | Template ID to use. Defaults to default template if not provided.    |
| `tags`         | string[] | No       | Tags to mark campaign.                                               |
| `headers`      | JSON     | No       | Key-value pairs to send as SMTP headers. Supports template expressions (e.g., `{{ .Subscriber.UUID }}`). Example: \[{"x-custom-header": "value"}, {"x-subscriber": "{{ .Subscriber.UUID }}"}\]. |
| `attribs`      | JSON     | No       | Optional JSON object attributes that can be used in the campaign message template. Example `{"location": "Somewhere"}`. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/campaigns' -X POST \
    -H 'Content-Type: application/json' \
    --data '{
        "name": "Test campaign",
        "subject": "Hello, world",
        "body": "<p>Welcome to our newsletter.</p>",
        "lists": [1],
        "from_email": "listmonk <noreply@listmonk.yoursite.com>",
        "content_type": "richtext",
        "messenger": "email",
        "type": "regular",
        "tags": ["test"],
        "template_id": 1
    }'
```

### Example response

```json
{
    "data": {
        "id": 1,
        "created_at": "2021-12-27T11:50:23.333485Z",
        "updated_at": "2021-12-27T11:50:23.333485Z",
        "views": 0,
        "clicks": 0,
        "bounces": 0,
        "lists": [{
            "id": 1,
            "name": "Default list"
        }],
        "started_at": null,
        "to_send": 1,
        "sent": 0,
        "uuid": "90c889cc-3728-4064-bbcb-5c1c446633b3",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Hello, world",
        "from_email": "listmonk \u003cnoreply@listmonk.yoursite.com\u003e",
        "body": "<p>Welcome to our newsletter.</p>",
        "body_source": null,
        "altbody": null,
        "send_at": null,
        "status": "draft",
        "content_type": "richtext",
        "tags": ["test"],
        "template_id": 1,
        "messenger": "email",
        "headers": {},
        "attribs": {}
    }
}
```

---

## POST /api/campaigns/{campaign_id}/test {#post-apicampaignscampaign_idtest}

Test campaign with arbitrary subscribers.

Use the same parameters in [POST /api/campaigns](#post-apicampaigns) in addition to the below parameters.

### Parameters

| Name          | Type     | Required | Description                                        |
| ------------- | -------- | -------- | -------------------------------------------------- |
| `subscribers` | string[] | Yes      | List of subscriber e-mails to send the message to. |

---

## PUT /api/campaigns/{campaign_id} {#put-apicampaignscampaign_id}

<span id="put-apicampaignscampaign_id_1"></span>

Update a specific campaign. Refer to parameters from [POST /api/campaigns](#post-apicampaigns).

---

## PUT /api/campaigns/{campaign_id}/status {#put-apicampaignscampaign_idstatus}

Change status of a campaign.

### Parameters

| Name          | Type   | Required | Description                                                          |
| ------------- | ------ | -------- | -------------------------------------------------------------------- |
| `campaign_id` | number | Yes      | Campaign ID to change status.                                        |
| `status`      | string | Yes      | New status for campaign: `draft`, `scheduled`, `running`, `paused` or `cancelled`. |

### Allowed status changes {#note}

| Current status | New status               |
| -------------- | ------------------------ |
| `draft`        | `scheduled` or `running` |
| `scheduled`    | `draft`                  |
| `running`      | `paused` or `cancelled`  |
| `paused`       | `running`                |

### Example request

```shell
curl -u 'api_user:token' -X PUT \
    'http://localhost:9000/api/campaigns/1/status' \
    -H 'Content-Type: application/json' \
    --data '{"status":"scheduled"}'
```

### Example response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.29451+01:00",
        "updated_at": "2020-04-08T19:35:17.331867+01:00",
        "views": 0,
        "clicks": 0,
        "lists": [
            {
                "id": 1,
                "name": "Default list"
            }
        ],
        "started_at": null,
        "to_send": 0,
        "sent": 0,
        "uuid": "57702beb-6fae-4355-a324-c2fd5b59a549",
        "type": "regular",
        "name": "Test campaign",
        "subject": "Welcome to listmonk",
        "from_email": "No Reply <noreply@yoursite.com>",
        "body": "<h3>Hi {{ .Subscriber.FirstName }}!</h3>\n\t\t\tThis is a test e-mail campaign. Your second name is {{ .Subscriber.LastName }} and you are from {{ .Subscriber.Attribs.city }}.",
        "send_at": "2020-03-15T17:36:41.293233+01:00",
        "status": "scheduled",
        "content_type": "richtext",
        "tags": [
            "test-campaign"
        ],
        "template_id": 1,
        "messenger": "email"
    }
}
```

---

## PUT /api/campaigns/{campaign_id}/archive {#put-apicampaignscampaign_idarchive}

Publish campaign to public archive.

### Parameters

| Name                  | Type        | Required | Description                                     |
| --------------------- | ----------- | -------- | ----------------------------------------------- |
| `campaign_id`         | number      | Yes      | Campaign ID to publish to public archive.       |
| `archive`             | boolean     | Yes      | State of the public archive.                    |
| `archive_template_id` | number      | No       | Archive template id. Defaults to 0.             |
| `archive_meta`        | JSON string | No       | Optional Metadata to use in campaign message or template. Eg: name, email. |
| `archive_slug`        | string      | No       | Name for page to be used in public archive URL. |

### Example request

```shell
curl -u 'api_user:token' -X PUT \
    'http://localhost:9000/api/campaigns/33/archive' \
    -H 'Content-Type: application/json' \
    --data '{
        "archive": true,
        "archive_template_id": 1,
        "archive_meta": {},
        "archive_slug": "my-newsletter-old-edition"
    }'
```

### Example response

```json
{
  "data": {
    "archive": true,
    "archive_template_id": 1,
    "archive_meta": {},
    "archive_slug": "my-newsletter-old-edition"
  }
}
```

---

## DELETE /api/campaigns/{campaign_id} {#delete-apicampaignscampaign_id}

Delete a campaign.

### Parameters

| Name          | Type   | Required | Description            |
| ------------- | ------ | -------- | ---------------------- |
| `campaign_id` | number | Yes      | Campaign ID to delete. |

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/campaigns/34'
```

### Example response

```json
{
    "data": true
}
```

---

## DELETE /api/campaigns {#delete-apicampaigns}

Delete multiple campaigns by IDs or by a search query.

### Parameters

| Name    | Type     | Required                      | Description                                                          |
| ------- | -------- | ----------------------------- | -------------------------------------------------------------------- |
| `id`    | number[] | Yes (if `query` not provided) | One or more campaign IDs to delete.                                  |
| `query` | string   | Yes (if `id` not provided)    | Fulltext search query to filter campaigns for deletion (same as GET query). |

### Example request (by IDs)

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/campaigns?id=10&id=11&id=12'
```

### Example request (by search query)

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/campaigns?query=test%20campaign'
```

### Example response

```json
{
    "data": true
}
```

{% endraw %}
