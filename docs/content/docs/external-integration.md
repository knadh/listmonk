+++
title = "Integrating with external systems"
weight = 130
+++

# Integrating with external systems

In many environments, a mailing list manager's subscriber database is not run independently but as a part of an existing customer database or a CRM. There are multiple ways of keeping listmonk in sync with external systems.

## Using APIs

The [subscriber APIs](@/docs/apis/subscribers.md) offer several APIs to manipulate the subscribers database, like addition, updation, and deletion. For bulk synchronisation, a CSV can be generated (and optionally zipped) and posted to the import API.

| Task | API |
| --- | --- |
| Add a subscriber when a customer signs up | [Create a subscriber](@/docs/apis/subscribers.md#post-apisubscribers) |
| Update selected fields without replacing subscriptions | [Patch a subscriber](@/docs/apis/subscribers.md#patch-apisubscriberssubscriber_id) |
| Remove a subscriber | [Delete a subscriber](@/docs/apis/subscribers.md#delete-apisubscriberssubscriber_id) |
| Synchronise many records at once | [Import a CSV file](@/docs/apis/import.md#post-apiimportsubscribers), optionally compressed as a ZIP |

Create an [API user](@/docs/apis/apis.md#auth) with permissions for the operations you need.

## Interacting directly with the DB

listmonk uses tables with simple schemas to represent subscribers (`subscribers`), lists (`lists`), and subscriptions (`subscriber_lists`). It is easy to add, update, and delete subscriber information directly with the database tables for advanced usecases. See the [table schemas](https://github.com/knadh/listmonk/blob/master/schema.sql) for more information.
