+++
title = "Lists"
weight = 200
extra.toc_depth = 2
+++

# API / Lists

[Create a list](#post-apilists) and use its numeric ID to [manage subscriptions](@/docs/apis/subscribers.md#put-apisubscriberslists). Public signup forms use [list UUIDs](#get-apipubliclists).

| Method | Endpoint                                        | Description               |
| ------ | ----------------------------------------------- | ------------------------- |
| GET    | [/api/lists](#get-apilists)                     | Retrieve all lists.       |
| GET    | [/api/public/lists](#get-apipubliclists)        | Retrieve public lists.    |
| GET    | [/api/lists/{list_id}](#get-apilistslist_id)    | Retrieve a specific list. |
| POST   | [/api/lists](#post-apilists)                    | Create a new list.        |
| PUT    | [/api/lists/{list_id}](#put-apilistslist_id)    | Update a list.            |
| DELETE | [/api/lists/{list_id}](#delete-apilistslist_id) | Delete a list.            |
| DELETE | [/api/lists](#delete-apilists)                  | Delete multiple lists.    |

---

## GET /api/lists {#get-apilists}

Retrieve lists.

<div role="alert" class="flex-col gap-1 mb-4">
  <strong>Note</strong>

Lists with `status: archived` are hidden from list selectors in campaigns, public subscription forms, and roles by default. They can only be viewed by filtering with `status=archived` or by viewing all lists without a status filter.

</div>

### Parameters

| Name       | Type     | Required | Description                                                    |
| ---------- | -------- | -------- | -------------------------------------------------------------- |
| `query`    | string   | No       | String for list name search.                                   |
| `status`   | string   | No       | Status to filter lists. Options: `active`, `archived`. Defaults to showing all lists if not specified. |
| `minimal`  | boolean  | No       | If `true`, returns lists without subscriber counts (faster). Defaults to `false`. |
| `tag`      | string[] | No       | Tags to filter lists. Repeat in the query for multiple values. |
| `order_by` | string   | No       | Sort by `name`, `status`, `created_at`, or `updated_at`.       |
| `order`    | string   | No       | `ASC` for ascending or `DESC` for descending.                  |
| `page`     | number   | No       | Page number for pagination.                                    |
| `per_page` | number   | No       | Results per page. Use `all` for all results.                   |

### Example request

```shell
# Get all lists
curl -u 'api_user:token' -G 'http://localhost:9000/api/lists' \
    -d 'page=1&per_page=100'

# Get only active lists
curl -u 'api_user:token' -G 'http://localhost:9000/api/lists' \
    -d 'status=active&per_page=100'

# Get archived lists with minimal data
curl -u 'api_user:token' -G 'http://localhost:9000/api/lists' \
    -d 'status=archived&minimal=true&per_page=all'
```

### Example response

```json
{
    "data": {
        "results": [
            {
                "id": 1,
                "created_at": "2020-02-10T23:07:16.194843+01:00",
                "updated_at": "2020-03-06T22:32:01.118327+01:00",
                "uuid": "ce13e971-c2ed-4069-bd0c-240e9a9f56f9",
                "name": "Default list",
                "type": "public",
                "optin": "double",
                "status": "active",
                "tags": [
                    "test"
                ],
                "subscriber_count": 2
            },
            {
                "id": 2,
                "created_at": "2020-03-04T21:12:09.555013+01:00",
                "updated_at": "2020-03-06T22:34:46.405031+01:00",
                "uuid": "f20a2308-dfb5-4420-a56d-ecf0618a102d",
                "name": "get",
                "type": "private",
                "optin": "single",
                "status": "active",
                "tags": [],
                "subscriber_count": 0
            }
        ],
        "total": 5,
        "per_page": 20,
        "page": 1
    }
}
```

---

## GET /api/public/lists {#get-apipubliclists}

Retrieve public lists with name and UUID to submit a subscription. This is an unauthenticated call to enable scripting to the [subscription form](@/docs/apis/subscribers.md#post-apipublicsubscription).

<div role="alert" class="flex-col gap-1 mb-4">
  <strong>Note</strong>

This endpoint only returns lists with `type: public` and `status: active`. Archived lists are never shown on public subscription forms.

</div>

### Example request

```shell
curl 'http://localhost:9000/api/public/lists'
```

### Example response

```json
[
  {
    "uuid": "55e243af-80c6-4169-8d7f-bc571e0269e9",
    "name": "Opt-in list"
  }
]
```

---

## GET /api/lists/{list_id} {#get-apilistslist_id}

Retrieve a specific list.

### Parameters

| Name      | Type   | Required | Description                 |
| --------- | ------ | -------- | --------------------------- |
| `list_id` | number | Yes      | ID of the list to retrieve. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/lists/5'
```

### Example response

```json
{
    "data": {
        "id": 5,
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:31:06.072483+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "Test list",
        "type": "public",
        "optin": "double",
        "status": "active",
        "tags": [],
        "subscriber_count": 0
    }
}
```

---

## POST /api/lists {#post-apilists}

Create a new list.

### Parameters

| Name          | Type     | Required | Description                       |
| ------------- | -------- | -------- | --------------------------------- |
| `name`        | string   | Yes      | Name of the new list.             |
| `type`        | string   | Yes      | Type of list. Options: `private`, `public`. |
| `optin`       | string   | Yes      | Opt-in type. Options: `single`, `double`. |
| `status`      | string   | No       | Status of the list. Options: `active`, `archived`. Defaults to `active`. |
| `tags`        | string[] | No       | Associated tags for a list.       |
| `description` | string   | No       | Description of the new list.      |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/lists' \
    -H 'Content-Type: application/json' \
    --data '{
        "name": "Test list",
        "type": "public",
        "optin": "single",
        "description": "This is a test list"
    }'
```

### Example response

```json
{
    "data": {
        "id": 5,
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:31:06.072483+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "Test list",
        "type": "public",
        "optin": "single",
        "status": "active",
        "tags": [],
        "subscriber_count": 0,
        "description": "This is a test list"
    }
}
```

---

## PUT /api/lists/{list_id} {#put-apilistslist_id}

Update a list.

### Parameters

| Name          | Type     | Required | Description                   |
| ------------- | -------- | -------- | ----------------------------- |
| `list_id`     | number   | Yes      | ID of the list to update.     |
| `name`        | string   | No       | New name for the list.        |
| `type`        | string   | No       | Type of list. Options: `private`, `public`. |
| `optin`       | string   | No       | Opt-in type. Options: `single`, `double`. |
| `status`      | string   | No       | Status of the list. Options: `active`, `archived`. |
| `tags`        | string[] | No       | Associated tags for the list. |
| `description` | string   | No       | Description of the list.      |

### Example request

```shell
curl -u 'api_user:token' -X PUT 'http://localhost:9000/api/lists/5' \
    --form 'name=modified test list' \
    --form 'type=private'
```

### Example response

```json
{
    "data": {
        "id": 5,
        "created_at": "2020-03-07T06:31:06.072483+01:00",
        "updated_at": "2020-03-07T06:52:15.208075+01:00",
        "uuid": "1bb246ab-7417-4cef-bddc-8fc8fc941d3a",
        "name": "modified test list",
        "type": "private",
        "optin": "single",
        "status": "active",
        "tags": [],
        "subscriber_count": 0,
        "description": "This is a test list"
    }
}
```

---

## DELETE /api/lists/{list_id} {#delete-apilistslist_id}

Delete a specific list.

### Parameters

| Name      | Type   | Required | Description               |
| --------- | ------ | -------- | ------------------------- |
| `list_id` | number | Yes      | ID of the list to delete. |

### Example request

```shell
curl -u 'api_user:token' -X DELETE 'http://localhost:9000/api/lists/1'
```

### Example response

```json
{
    "data": true
}
```

---

## DELETE /api/lists {#delete-apilists}

Delete multiple lists by IDs or by a search query.

<div role="alert" class="flex-col gap-1 mb-4">
  <strong>Note</strong>

Users can only delete lists they have `manage` permission for. Any lists in the query that the user doesn't have permission to manage are ignored.

</div>

### Parameters

| Name    | Type     | Required                      | Description                                                        |
| ------- | -------- | ----------------------------- | ------------------------------------------------------------------ |
| `id`    | number[] | Yes (if `query` not provided) | One or more list IDs to delete.                                    |
| `query` | string   | Yes (if `id` not provided)    | Search query to filter lists for deletion (same as the GET query). |

### Example request (by IDs)

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/lists?id=10&id=11&id=12'
```

### Example request (by search query)

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/lists?query=test%20list'
```

### Example response

```json
{
    "data": true
}
```
