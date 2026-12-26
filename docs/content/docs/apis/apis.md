+++
title = "API overview"
weight = 170
extra.group = "API"
+++

# APIs

All features that are available on the listmonk dashboard are also available as REST-like HTTP APIs that can be interacted with directly. Request and response bodies are JSON unless explicitly stated otherwise. This allows easy scripting of listmonk and integration with other systems, for instance, synchronisation with external subscriber databases.

<div role="alert" class="flex-col gap-1 mb-4">
  <strong>Note</strong>

The [OpenAPI reference](/docs/swagger/) also covers settings, user management, roles, and maintenance.

</div>

## Auth

HTTP API requests support BasicAuth and `Authorization: token` headers. API users and tokens with the required permissions can be created and managed on the admin UI (**Users → New**). Replace `api_user` and `token` in the examples with the username and token.

### BasicAuth example

```shell
curl -u 'api_user:token' 'http://localhost:9000/api/lists'
```

### Authorization token example

```shell
curl -H 'Authorization: token api_user:token' 'http://localhost:9000/api/lists'
```

## Permissions

- **User role**: Permissions allowed for a user are defined as a *User role* (**Users → User roles**) and then attached to a user.
- **List role**: Read / write permissions per-list can be defined as a *List role* (**Users → User roles**) and then attached to a user.

In a *User role*, `lists:get_all` or `lists:manage_all` permission supersede and override any list specific permissions for a user defined in a *List role*.

To manage lists and subscriber list subscriptions via API requests, ensure that the appropriate [permissions](@/docs/roles-and-permissions.md) are attached to the API user.

## Response structure

All responses from the API server are JSON with the content-type application/json unless explicitly stated otherwise.

### Successful request

Most JSON responses contain the full payload in the `data` key. Exceptions include [public lists](@/docs/apis/lists.md#get-apipubliclists) and [subscriber exports](@/docs/apis/subscribers.md#get-apisubscriberssubscriber_idexport).

```http
HTTP/1.1 200 OK
Content-Type: application/json

{
    "data": {}
}
```

### Failed request

A failure response is preceded by the corresponding 4xx or 5xx HTTP header. There may be an optional `data` key with additional payload.

```http
HTTP/1.1 500 Internal Server Error
Content-Type: application/json

{
    "message": "Error message"
}
```

### Timestamps

All timestamp fields are in the format `2019-01-01T09:00:00.000000+05:30`. The seconds component is suffixed by fractional seconds, followed by the timezone offset. A trailing `Z` indicates UTC.

### Common HTTP error codes

| Code | Meaning                                               |
| ---- | ----------------------------------------------------- |
| 400  | Missing or bad request parameters or values           |
| 403  | Access denied. Check the credentials and permissions. |
| 404  | Request resource was not found                        |
| 405  | Request method (GET, POST etc.) is not allowed on the requested endpoint |
| 410  | The requested resource is gone permanently            |
| 422  | Unprocessable entity. Unable to process request as it contains invalid data |
| 429  | Too many requests to the API (rate limiting)          |
| 500  | Something unexpected went wrong                       |
| 502  | Invalid response from an upstream server.             |
| 503  | Service unavailable.                                  |
| 504  | Gateway timeout.                                      |

## OpenAPI (Swagger) spec

Browse the [interactive API reference](/docs/swagger/) or download the [OpenAPI specification](/docs/swagger/collections.yaml).
