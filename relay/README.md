# Bellcote relay

The off-chain half of Bellcote. It follows the Gno tx-indexer and sends
alerts to Telegram.

It never decides who may reach whom: the `bell` realm already enforced that
on chain. The relay only routes:

- **Bellcote's own events** rebuild its view of the chain: watches
  (`WatchAdded`, `WatchRemoved`) and chat links (`ChannelLinkRequested`,
  `ChannelUnlinked`).
- **`Notice` events** go to the recipient's linked chats.
- **Every other realm's events** are matched against watches. If a watch has
  an `attr_key`, the event must carry the owner's address in that attribute.

## How it stays correct

| Situation | What happens |
| --- | --- |
| Normal running | Streams every successful transaction over the indexer websocket (`graphql-transport-ws`) and filters locally. Onyx carries about 4,200 transactions a day, so this is light. |
| Restart or dropped stream | Catches up from the saved height over HTTP in 500-block windows, then streams again. Reconnects with backoff from 2 s to 1 min. |
| Gap between catch-up and stream | Filled automatically before the first live transaction is handled. |
| The same block seen twice | Harmless: state changes are idempotent and each delivery is recorded, so nobody gets a message twice. |
| Long downtime | Events older than `MAX_ALERT_AGE` blocks still update state but don't alert, so users aren't flooded with stale news. |
| Telegram rate limits | Outbox paces at one message per second per chat and 25 per second overall, and retries on HTTP 429. |

State (cursor, watches, links, open codes, recent deliveries) is saved
atomically to one JSON file every 5 seconds and on shutdown.

## Linking a chat

1. The user sends `/start` to the bot.
2. The bot creates a random code, stores its sha256 for 30 minutes, and
   replies with the hash and a gnoweb link that opens `LinkChannel` with the
   hash filled in, plus the equivalent `gnokey` command.
3. The user signs `LinkChannel(hash)` with their wallet.
4. The relay sees `ChannelLinkRequested`, matches the hash to the chat, and
   confirms. Each code works once, so someone who copies the hash from the
   chain can't take over the chat.

Bot commands: `/start`, `/status`, `/watches`, `/stop`.

## Run it

1. Create a bot with [@BotFather](https://t.me/BotFather) and copy its token.
2. Deploy the `bell` realm (see the main README) and note its package path
   and the block height it was deployed at.
3. Run:

```sh
export BELLCOTE_PKG=gno.land/r/g1youraddress/bell/v0
export TELEGRAM_TOKEN=123456:ABC...
export START_HEIGHT=<deploy block height>
go run ./cmd/bellcote-relay
```

### On a server, with Docker Compose

This is the recommended way to keep it running. It restarts on crashes and
reboots, and keeps state on a volume.

```sh
git clone https://github.com/phoenix-2203/bellcote.git
cd bellcote/relay
cp .env.example .env
nano .env            # paste your TELEGRAM_TOKEN
docker compose up -d --build
docker compose logs -f   # wait for "caught up ... streaming", then Ctrl+C
```

To update later: `git pull && docker compose up -d --build`.

Only one relay may use a bot token at a time; stop any other copy first.
A new server starts with empty state, so send `/start` to the bot again
and sign the new `LinkChannel` call to re-link your chat.

Without `TELEGRAM_TOKEN`, alerts are printed to the console instead, which is
handy for a dry run.

### Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `BELLCOTE_PKG` | (required) | Path of the deployed bell realm |
| `TELEGRAM_TOKEN` | empty: print to console | Bot token from BotFather |
| `START_HEIGHT` | latest block | First-run start height. Use the realm's deploy height so no watch is missed. Ignored once state exists. |
| `STATE_FILE` | `bellcote-state.json` | Where state is saved |
| `MAX_ALERT_AGE` | `600` | Blocks after which an event no longer alerts (about 40 min) |
| `INDEXER_HTTP` | Onyx indexer | GraphQL HTTP endpoint |
| `INDEXER_WS` | Onyx indexer | GraphQL websocket endpoint |
| `GNOWEB_URL` | `https://onyx.testnets.gno.land` | Used for links in messages |
| `CHAIN_ID` / `RPC_URL` | `onyx-1` / Onyx RPC | Shown in the `gnokey` command the bot gives users |
| `TX_URL_FORMAT` | empty | Optional explorer link for watch alerts, e.g. `https://explorer.example/tx/%s` |

## Tests

```sh
go test -race ./...
```

- **Indexer client:** parses responses captured from the live Onyx indexer,
  and follows the websocket protocol, including ping and pong.
- **Engine:** watch matching on a real TallyPact `MilestoneApproved`
  transaction from Onyx, replay safety, stale-event handling, the link flow
  and a copied hash attack.
- **Bot:** the `/start` reply, commands, and retry on 429, against a fake
  Telegram server.
- **End to end:** the real `run()` against a fake indexer and a fake
  Telegram. It covers linking, a watch match, a notice, then a dropped stream
  with a notice missed while disconnected, which must arrive exactly once.
