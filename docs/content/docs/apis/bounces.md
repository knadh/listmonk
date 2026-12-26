+++
title = "Bounces"
weight = 260
extra.toc_depth = 2
+++

# API / Bounces

[Configure bounce processing](@/docs/bounces.md) before querying records. To record new events, use the [bounce webhook](@/docs/bounces.md#webhook-api).

Method   | Endpoint                                                | Description
---------|---------------------------------------------------------|------------------------------------------------
GET      | [/api/bounces](#get-apibounces)                         | Retrieve bounce records.
DELETE   | [/api/bounces?all=true](#delete-apibounces)             | Delete all bounce records.
DELETE   | [/api/bounces?id=…](#delete-apibounces_1)               | Delete selected bounce records.
DELETE   | [/api/bounces/{bounce_id}](#delete-apibouncesbounce_id) | Delete specific bounce record.

---

## GET /api/bounces {#get-apibounces}

Retrieve the bounce records. Filter by campaign, source or bounce type. This example retrieves the two most recent records for campaign `1`.

### Parameters

| Name          | Type   | Required | Description                                                 |
| ------------- | ------ | -------- | ----------------------------------------------------------- |
| `campaign_id` | number | No       | Filter by campaign ID.                                      |
| `source`      | string | No       | Filter by the source that reported the bounce.              |
| `type`        | string | No       | Filter by bounce type.                                      |
| `page`        | number | No       | Page number for pagination.                                 |
| `per_page`    | number | No       | Results per page. Set to `all` to return all results.       |
| `order_by`    | string | No       | Sort by `email`, `campaign_name`, `source` or `created_at`. |
| `order`       | string | No       | Sort in `asc` or `desc` order.                              |

### Example request

```shell
curl -u 'api_user:token' -G 'http://localhost:9000/api/bounces' \
    -d 'campaign_id=1&page=1&per_page=2&order_by=created_at&order=desc'
```

### Example response

```json
{
  "data": {
    "results": [
      {
        "id": 839971,
        "type": "hard",
        "source": "demo",
        "meta": {
          "some": "parameter"
        },
        "created_at": "2024-08-20T23:54:22.851858Z",
        "email": "gilles.deleuze@example.app",
        "subscriber_uuid": "32ca1f3e-1a1d-42e1-af04-df0757f420f3",
        "subscriber_id": 60,
        "campaign": {
          "id": 1,
          "name": "Test campaign"
        }
      },
      {
        "id": 839725,
        "type": "hard",
        "source": "demo",
        "meta": {
          "some": "parameter"
        },
        "created_at": "2024-08-20T22:46:36.393547Z",
        "email": "gottfried.leibniz@example.app",
        "subscriber_uuid": "5911d3f4-2346-4bfc-aad2-eb319ab0e879",
        "subscriber_id": 13,
        "campaign": {
          "id": 1,
          "name": "Test campaign"
        }
      }
    ],
    "query": "",
    "total": 528,
    "per_page": 2,
    "page": 1
  }
}
```

---

## DELETE /api/bounces?all=true {#delete-apibounces}

Delete all bounces.

### Parameters

| Name  | Type    | Required | Description                        |
| ----- | ------- | -------- | ---------------------------------- |
| `all` | boolean | Yes      | Set to `true` to confirm deletion. |

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/bounces?all=true'
```

### Example response

```json
{
    "data": true
}
```

---

## DELETE /api/bounces?id=… {#delete-apibounces_1}

Delete multiple bounce records. Repeat `id` for each record to delete.

### Parameters

| Name | Type   | Required | Description       |
| ---- | ------ | -------- | ----------------- |
| `id` | number | Yes      | Bounce record ID. |

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/bounces?id=840965&id=840168&id=840879'
```

### Example response

```json
{
    "data": true
}
```

---

## DELETE /api/bounces/{bounce_id} {#delete-apibouncesbounce_id}

Delete a specific bounce record by ID.

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/bounces/840965'
```

### Example response

```json
{
    "data": true
}
```
