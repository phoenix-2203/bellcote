# Bellcote MCP server

Lets an AI agent (Claude, Cursor, any MCP client) work with Bellcote on Gno.land: read someone's inbox and watches, check a sending realm's record, and hand them a one-approval link to set up an alert.

It never holds keys and never writes to the chain. Anything that changes the chain comes back as a link to Bellcote's signing page, which the person opens and approves in Adena.

## Tools

| Tool | What it does |
| --- | --- |
| `bellcote_inbox` | Notices realms have sent an address, newest first, with read state (`InboxJSON`) |
| `bellcote_account` | An address's watches, allowed senders and whether a chat is linked (`AccountJSON`) |
| `bellcote_stats` | Totals: notices posted and read, active watches, sending realms, users (`StatsJSON`) |
| `bellcote_sender` | A sending realm's record (`SenderJSON`) |
| `bellcote_watch_link` | Link to add a watch: an event that names the person, or one fixed value (one fact, one campaign) |
| `bellcote_allow_link` | Link to let a realm send the person notices |
| `bellcote_poke_link` | Link to poke a friend through the Poke demo app |

Every tool takes `network`: `mainnet` (default) or `testnet` (Onyx).

## Use it

```sh
cd mcp && npm install
```

Then add it to your MCP client, for example Claude Desktop's `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "bellcote": { "command": "node", "args": ["/path/to/bellcote/mcp/src/index.js"] }
  }
}
```

Ask things like "what's in my Bellcote inbox, g1…?" or "give me a link to get pinged when Coo campaign 4 is claimed".

## Test

```sh
npm test            # unit tests, no network
LIVE=1 npm test     # also reads StatsJSON from mainnet
```

The watch filter uses the same rule as the signing page and the relay, and a test checks it against the live Kini watch (`fact:6322988b…`).
