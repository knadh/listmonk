+++
title = "Querying and segmenting subscribers"
weight = 80
+++

# Querying and segmenting subscribers

listmonk allows the writing of partial Postgres SQL expressions to query, filter, and segment subscribers. Enter just the condition in the subscriber query box. For example, to find everyone with an address at `domain.com`, use the following expression.

```sql
subscribers.email LIKE '%@domain.com'
```

The [subscriber API](@/docs/apis/subscribers.md#get-apisubscribers) accepts the same expression in the `query` parameter. See the [SQL query permission](@/docs/roles-and-permissions.md#subscriberssql_query) before granting access.

## Database fields

These are the fields in the subscriber database that can be queried.

| Field                    | Description                                                                                         |
| ------------------------ | --------------------------------------------------------------------------------------------------- |
| `subscribers.uuid`       | The randomly generated unique ID of the subscriber                                                  |
| `subscribers.email`      | E-mail ID of the subscriber                                                                         |
| `subscribers.name`       | Name of the subscriber                                                                              |
| `subscribers.status`     | Status of the subscriber (`enabled`, `disabled`, `blocklisted`)                                     |
| `subscribers.attribs`    | Map of arbitrary attributes represented as JSON. Accessed via the `->` and `->>` Postgres operator. |
| `subscribers.created_at` | Timestamp when the subscriber was first added                                                       |
| `subscribers.updated_at` | Timestamp when the subscriber was modified                                                          |

## Sample attributes

Here's a sample JSON map of attributes assigned to an imaginary subscriber.

```json
{
  "city": "Bengaluru",
  "likes_tea": true,
  "spoken_languages": ["English", "Malayalam"],
  "projects": 3,
  "stack": {
    "frameworks": ["echo", "go"],
    "languages": ["go", "python"],
    "preferred_language": "go"
  }
}
```

![Editing a subscriber’s JSON attributes](/docs/images/edit-subscriber.png)

## Sample SQL query expressions

![Filtering subscribers with a SQL expression](/docs/images/query-subscribers.png)

### Find a subscriber by e-mail

Use `=` for a single address or `LIKE` for a pattern.

```sql
subscribers.email = 'some@domain.com'
```

### Find a subscriber by name

Find all subscribers whose name starts with John.

```sql
subscribers.name LIKE 'John%'
```

### Multiple conditions

Find all Johns who have been blocklisted.

```sql
subscribers.name LIKE 'John%' AND subscribers.status = 'blocklisted'
```

### Querying subscribers who viewed the campaign email

Find all subscribers who viewed the campaign email. Replace `123` with the campaign ID.

```sql
EXISTS (
    SELECT 1 FROM campaign_views
    WHERE campaign_views.subscriber_id = subscribers.id
      AND campaign_views.campaign_id = 123
)
```

### Querying attributes

The `->>` operator returns the value as text. Find all subscribers who live in Bengaluru and have done more than 3 projects. Here `projects` is cast into an integer so that we can apply the numerical operator `>`.

```sql
subscribers.attribs->>'city' = 'Bengaluru' AND
    (subscribers.attribs->>'projects')::INT > 3
```

### Querying nested attributes

Find all blocklisted subscribers who like to drink tea, can code Python and prefer coding Go.

The `->` operator returns the value as a structure. The `?` operator checks for the existence of a value in a list.

```sql
subscribers.status = 'blocklisted' AND
    (subscribers.attribs->>'likes_tea')::BOOLEAN = true AND
    subscribers.attribs->'stack'->'languages' ? 'python' AND
    subscribers.attribs->'stack'->>'preferred_language' = 'go'
```

To learn how to write SQL expressions to do advanced querying on JSON attributes, refer to the Postgres [JSONB documentation](https://www.postgresql.org/docs/11/functions-json.html).
