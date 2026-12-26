+++
title = "Import"
weight = 210
extra.toc_depth = 2
+++

# API / Import

[Upload a subscriber file](#post-apiimportsubscribers), then check [progress](#get-apiimportsubscribers) and [logs](#get-apiimportsubscriberslogs) while it runs.

Method   | Endpoint                                        | Description
---------|-------------------------------------------------|------------------------------------------------
GET      | [/api/import/subscribers](#get-apiimportsubscribers) | Retrieve import statistics.
GET      | [/api/import/subscribers/logs](#get-apiimportsubscriberslogs) | Retrieve import logs.
POST     | [/api/import/subscribers](#post-apiimportsubscribers) | Upload a file for bulk subscriber import.
DELETE   | [/api/import/subscribers](#delete-apiimportsubscribers) | Stop and remove an import.

---

## GET /api/import/subscribers {#get-apiimportsubscribers}

Retrieve the status of an ongoing import.

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/import/subscribers'
```

### Example response

```json
{
    "data": {
        "name": "",
        "total": 0,
        "imported": 0,
        "status": "none"
    }
}
```

---

## GET /api/import/subscribers/logs {#get-apiimportsubscriberslogs}

Retrieve logs from an ongoing import.

### Example request

```shell
curl -u 'api_user:token' \
    'http://localhost:9000/api/import/subscribers/logs'
```

### Example response

```json
{
    "data": "2020/04/08 21:55:20 processing 'import.csv'\n2020/04/08 21:55:21 imported finished\n"
}
```

---

## POST /api/import/subscribers {#post-apiimportsubscribers}

Send a CSV (optionally ZIP compressed) file to import subscribers. Use a multipart form POST. The import runs in the background. For ZIP files, listmonk reads only the first CSV.

### Parameters

| Name     | Type        | Required | Description                              |
| -------- | ----------- | -------- | ---------------------------------------- |
| `params` | JSON string | Yes      | Stringified JSON with import parameters. |
| `file`   | file        | Yes      | File for upload.                         |

### `params` (JSON string)

| Name                  | Type     | Required | Description                                                          |
| --------------------- | -------- | -------- | -------------------------------------------------------------------- |
| `mode`                | string   | Yes      | `subscribe` or `blocklist`.                                          |
| `delim`               | string   | Yes      | Single character indicating delimiter used in the CSV file, eg: `,`  |
| `lists`               | number[] | No       | Array of list IDs to subscribe to.                                   |
| `subscription_status` | string   | No       | `unconfirmed` (default for `subscribe`), `confirmed` or `unsubscribed` (default for `blocklist`). |
| `overwrite`           | boolean  | No       | Whether to overwrite the subscriber parameters including subscriptions or ignore records that are already present in the database. |

### Example request

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/import/subscribers' \
    -F 'params={
        "mode": "subscribe",
        "subscription_status": "confirmed",
        "delim": ",",
        "lists": [1, 2],
        "overwrite": true
    }' \
    -F 'file=@/path/to/subs.csv'
```

### Example response

```json
{
    "data": {
        "name": "subs.csv",
        "total": 0,
        "imported": 0,
        "status": "importing"
    }
}
```

---

## DELETE /api/import/subscribers {#delete-apiimportsubscribers}

Stop and delete an ongoing import.

### Example request

```shell
curl -u 'api_user:token' -X DELETE \
    'http://localhost:9000/api/import/subscribers'
```

### Example response

```json
{
    "data": {
        "name": "",
        "total": 0,
        "imported": 0,
        "status": "none"
    }
}
```
