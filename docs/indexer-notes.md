# Indexer notes (checked live on Onyx, 5 Dec 2026)

These are the facts the relay is built on. Each was confirmed by running the
query against the public Onyx indexer, not taken from docs alone.

## Endpoints

| What | URL |
| --- | --- |
| GraphQL (HTTP POST) | `https://indexer.onyx.testnets.gno.land/graphql/query` |
| GraphQL subscriptions (websocket) | `wss://indexer.onyx.testnets.gno.land/graphql/query` |
| Playground | `https://indexer.onyx.testnets.gno.land/graphql` |
| RPC | `https://rpc.onyx.testnets.gno.land:443`, chain ID `onyx-1` |

Onyx runs Gno `v1.8.1-rc.1`. Bellcote is written and tested against that tag.

## What works

- **Live push.** Websocket subscriptions use the `graphql-transport-ws`
  protocol. `subscription { getBlocks(where:{}) { height } }` streamed new
  heights within seconds. `getTransactions` is also available as a
  subscription with the same `where` filter as the query.
- **Filter by event.** `where.response.events.GnoEvent` filters on `type`,
  `pkg_path` and `attrs { key value }`. That is exactly what matching a watch
  needs.
- **Read call arguments.** `messages.value.MsgCall` exposes `caller`,
  `pkg_path`, `func` and `args`.
- **Zero-integration is real.** The competitor realm
  `gno.land/r/g1cslle2flqyvf0vk30l4jqlrz8zzn3xf3f5kwc9/tallypact` emits
  `MilestoneApproved` with a `recipient` attribute. A Bellcote watch
  `AddWatch(<that path>, "MilestoneApproved", "recipient")` would alert the
  recipient without TallyPact changing any code.

## Trust note

The `pkg_path` on a `GnoEvent` is set by the VM to the realm that emitted it.
A realm cannot emit an event that appears to come from another realm, so a
watch on `pkg_path` cannot be spoofed by third parties.

## Queries the relay uses

New Bellcote events (notices, watches, links), streamed:

```graphql
subscription {
  getTransactions(where: {
    success: { eq: true }
    response: { events: { GnoEvent: { pkg_path: { eq: "gno.land/r/<ns>/bell/v1" } } } }
  }) {
    hash
    block_height
    response { events { ... on GnoEvent { type pkg_path attrs { key value } } } }
  }
}
```

Events from a watched realm, since a block height (used to catch up after a
restart):

```graphql
query ($since: Int!, $pkg: String!, $type: String!) {
  getTransactions(where: {
    block_height: { gt: $since }
    success: { eq: true }
    response: { events: { GnoEvent: { pkg_path: { eq: $pkg }, type: { eq: $type } } } }
  }) {
    hash
    block_height
    response { events { ... on GnoEvent { type pkg_path attrs { key value } } } }
  }
}
```

`getTransactions` also takes `order` and `limit` arguments for paging.
