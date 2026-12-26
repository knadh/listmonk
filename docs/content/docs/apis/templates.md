+++
title = "Templates"
weight = 240
extra.toc_depth = 2
+++

{% raw %}
# API / Templates

[Create a template](#post-apitemplates) and [preview its HTML](#get-apitemplatestemplate_idpreview). See [Templating](@/docs/templating.md) for the expressions available in campaign and transactional templates.

| Method | Endpoint                                                                    | Description                     |
| ------ | --------------------------------------------------------------------------- | ------------------------------- |
| GET    | [/api/templates](#get-apitemplates)                                         | Retrieve all templates.         |
| GET    | [/api/templates/{template_id}](#get-apitemplatestemplate_id)                | Retrieve a template.            |
| GET    | [/api/templates/{template_id}/preview](#get-apitemplatestemplate_idpreview) | Retrieve template HTML preview. |
| POST   | [/api/templates](#post-apitemplates)                                        | Create a template.              |
| POST   | /api/templates/preview                                                      | Render and preview a template.  |
| PUT    | [/api/templates/{template_id}](#put-apitemplatestemplate_id)                | Update a template.              |
| PUT    | [/api/templates/{template_id}/default](#put-apitemplatestemplate_iddefault) | Set default template.           |
| DELETE | [/api/templates/{template_id}](#delete-apitemplatestemplate_id)             | Delete a template.              |

---

## GET /api/templates {#get-apitemplates}

Retrieve all templates.

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/templates'
```

### Example response

```json
{
    "data": [
        {
            "id": 1,
            "created_at": "2020-03-14T17:36:41.288578+01:00",
            "updated_at": "2020-03-14T17:36:41.288578+01:00",
            "name": "Default template",
            "body": "{{ template \"content\" . }}",
            "body_source": null,
            "type": "campaign",
            "is_default": true
        }
    ]
}
```

---

## GET /api/templates/{template_id} {#get-apitemplatestemplate_id}

Retrieve a specific template.

### Parameters

| Name          | Type   | Required | Description                     |
| ------------- | ------ | -------- | ------------------------------- |
| `template_id` | number | Yes      | ID of the template to retrieve. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/templates/1'
```

### Example response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "Default template",
        "body": "{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": true
    }
}
```

---

## GET /api/templates/{template_id}/preview {#get-apitemplatestemplate_idpreview}

Retrieve the HTML preview of a template.

### Parameters

| Name          | Type   | Required | Description                    |
| ------------- | ------ | -------- | ------------------------------ |
| `template_id` | number | Yes      | ID of the template to preview. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/templates/1/preview'
```

### Example response

```html
<p>Hi there</p>
<p>Lorem ipsum dolor sit amet, consectetur adipiscing elit. Duis et elit ac elit sollicitudin condimentum non a magna.
	Sed tempor mauris in facilisis vehicula. Aenean nisl urna, accumsan ac tincidunt vitae, interdum cursus massa.
	Interdum et malesuada fames ac ante ipsum primis in faucibus. Aliquam varius turpis et turpis lacinia placerat.
	Aenean id ligula a orci lacinia blandit at eu felis. Phasellus vel lobortis lacus. Suspendisse leo elit, luctus sed
	erat ut, venenatis fermentum ipsum. Donec bibendum neque quis.</p>

<h3>Sub heading</h3>
<p>Nam luctus dui non placerat mattis. Morbi non accumsan orci, vel interdum urna. Duis faucibus id nunc ut euismod.
	Curabitur et eros id erat feugiat fringilla in eget neque. Aliquam accumsan cursus eros sed faucibus.</p>

<p>Here is a link to <a href="https://listmonk.app" target="_blank">listmonk</a>.</p>
```

---

## POST /api/templates {#post-apitemplates}

Create a template. For a campaign template, include `{{ template "content" . }}` where the campaign body should appear. For a transactional template, supply a subject.

### Parameters

| Name          | Type   | Required | Description                                                          |
| ------------- | ------ | -------- | -------------------------------------------------------------------- |
| `name`        | string | Yes      | Name of the template.                                                |
| `type`        | string | Yes      | Type of the template (`campaign`, `campaign_visual`, or `tx`).       |
| `subject`     | string | For `tx` | Subject line for the template (only for `tx`)                        |
| `body_source` | string | No       | If type is `campaign_visual`, the JSON source for the email-builder template. |
| `body`        | string | Yes      | HTML body of the template.                                           |

### Example request

```shell
curl -u 'api_user:token' -X POST 'http://localhost:9000/api/templates' \
    -H 'Content-Type: application/json' \
--data '{
        "name": "New template",
        "type": "campaign",
        "body": "<h1>Newsletter</h1>{{ template \"content\" . }}"
    }'
```

### Example response

```json
{
    "data": {
        "id": 2,
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "New template",
        "body": "<h1>Newsletter</h1>{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": false
    }
}
```

---

## PUT /api/templates/{template_id} {#put-apitemplatestemplate_id}

Update a template. Refer to parameters from [POST /api/templates](#post-apitemplates).

---

## PUT /api/templates/{template_id}/default {#put-apitemplatestemplate_iddefault}

Set a template as the default.

### Parameters

| Name          | Type   | Required | Description                           |
| ------------- | ------ | -------- | ------------------------------------- |
| `template_id` | number | Yes      | ID of the template to set as default. |

### Example request

```shell
curl -u 'api_user:token' -X PUT \
    'http://localhost:9000/api/templates/1/default'
```

### Example response

```json
{
    "data": {
        "id": 1,
        "created_at": "2020-03-14T17:36:41.288578+01:00",
        "updated_at": "2020-03-14T17:36:41.288578+01:00",
        "name": "Default template",
        "body": "{{ template \"content\" . }}",
        "body_source": null,
        "type": "campaign",
        "is_default": true
    }
}
```

---

## DELETE /api/templates/{template_id} {#delete-apitemplatestemplate_id}

Delete a template.

### Parameters

| Name          | Type   | Required | Description                   |
| ------------- | ------ | -------- | ----------------------------- |
| `template_id` | number | Yes      | ID of the template to delete. |

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/templates/35'
```

### Example response

```json
{
    "data": true
}
```

{% endraw %}
