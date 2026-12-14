# Bellcote relay

The off-chain half of Bellcote. It follows the Gno tx-indexer and sends
alerts to Telegram and Discord.

It never decides who may reach whom: the `bell` realm already enforced that
on chain. The relay only routes:

- **Bellcote's own events** rebuild its view of the chain: watches
  (`WatchAdded`, `WatchRemoved`) and chat links (`ChannelLinkRequested`,
  `ChannelUnlinked`).
- **`Notice` events** go to the recipient's linked chats.
- **Every other realm's events** are matched against watches. If a watch has
  an `attr_key`, the event must carry the owner's address in that attribute.

## What people receive

Every alert and bot reply is built once as a structured message (tone,
title, one line of context, labelled fields, buttons, footer) and
rendered natively: Telegram HTML cards with inline buttons, Discord embeds
coloured by tone with link buttons. Chain data is made readable on the way:
`ChallengeCreated` becomes "Challenge created", addresses are shortened to
`g1xh3nh…8d6al`, realm paths to `tengen/v3`, and the field that matched the
reader is left out because it's them.

| Alert | Buttons |
| --- | --- |
| Watched event | Open the realm · Inbox · Mute this app |
| Notice | Open · Mark as read (pre-filled `Ack`) · Inbox · Mute this app |
| Chat linked | Open inbox · Add a watch · Allow a realm |

Realm text is escaped for each platform, so a title can't format, link or
ping (`@everyone` is defused on Discord).

### Mutes

The mute button asks how long (1 hour, 8 hours, 1 day or 1 week), then
silences one source in one chat and turns into an Unmute button that says
how long it was muted for. Muting on Telegram leaves Discord alone.
Mutes survive restarts, expire by themselves, are cleared when a chat is
unlinked, and `/unmute` lifts them all. In a Discord server only members
who can manage the channel may mute it.

## How it stays correct

| Situation | What happens |
| --- | --- |
| Normal running | Streams every successful transaction over the indexer websocket (`graphql-transport-ws`) and filters locally. Onyx carries about 4,200 transactions a day, so this is light. |
| Restart or dropped stream | Catches up from the saved height over HTTP in 500-block windows, then streams again. Reconnects with backoff from 2 s to 1 min. |
| Gap between catch-up and stream | Filled automatically before the first live transaction is handled. |
| The same block seen twice | Harmless: state changes are idempotent and each delivery is recorded, so nobody gets a message twice. |
| Long downtime | Events older than `MAX_ALERT_AGE` blocks still update state but don't alert, so users aren't flooded with stale news. |
| Telegram rate limits | Outbox paces at one message per second per chat and 25 per second overall, and retries on HTTP 429. |
| Discord rate limits | Handled by discordgo, which waits out each route's limit before sending. |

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

Telegram commands: `/start`, `/status`, `/watches`, `/unmute`, `/stop`.

On Discord the same flow runs through one slash command, `/bellcote`, with
`link`, `status`, `watches`, `unmute`, `stop` and `help`. Replies are only visible to the person
who ran the command, so a link code is never shown to a whole server. Anyone
can link a DM with the bot; in a server channel, only members with Manage
Channels or Administrator can link or stop it, so a team channel can follow a
team multisig or a DAO address.

Links are stored as `platform:id` targets (`tg:123`, `dc:456`), so one Gno
address can be linked to several chats on both apps at once.

## Run it

1. Create a bot for at least one app:
   - **Telegram:** talk to [@BotFather](https://t.me/BotFather) and copy the token.
   - **Discord:** in the [Developer Portal](https://discord.com/developers/applications),
     create an application, open **Bot**, press **Reset Token** and copy it.
     No privileged intents are needed. To add it to a server, open
     **OAuth2 → URL Generator**, tick `bot` and `applications.commands`, tick
     the **Send Messages** permission, and open the generated URL. To use it
     in DMs instead, open the bot's profile from any shared server and send
     `/bellcote link`.
2. Deploy the `bell` realm (see the main README) and note its package path
   and the block height it was deployed at.
3. Run:

```sh
export BELLCOTE_PKG=gno.land/r/g1youraddress/bell/v2
export TELEGRAM_TOKEN=123456:ABC...   # and/or DISCORD_TOKEN=...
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
nano .env            # paste your TELEGRAM_TOKEN and/or DISCORD_TOKEN
docker compose up -d --build
docker compose logs -f   # wait for "caught up ... streaming", then Ctrl+C
```

To update later: `git pull && docker compose up -d --build`.

Only one relay may use a bot token at a time; stop any other copy first.
A new server starts with empty state, so send `/start` to the bot again
and sign the new `LinkChannel` call to re-link your chat.

Without any token, alerts are printed to the console instead, which is handy
for a dry run. The `/bellcote` command is registered globally when the bot
starts; Discord can take a minute to show it the first time.

### Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `BELLCOTE_PKG` | (required) | Path of the deployed bell realm |
| `TELEGRAM_TOKEN` | empty: Telegram off | Bot token from BotFather |
| `DISCORD_TOKEN` | empty: Discord off | Bot token from the Discord Developer Portal |
| `START_HEIGHT` | latest block | First-run start height. Use the realm's deploy height so no watch is missed. Ignored once state exists. |
| `STATE_FILE` | `bellcote-state.json` | Where state is saved |
| `MAX_ALERT_AGE` | `600` | Blocks after which an event no longer alerts (about 40 min) |
| `INDEXER_HTTP` | Onyx indexer | GraphQL HTTP endpoint |
| `INDEXER_WS` | Onyx indexer | GraphQL websocket endpoint |
| `GNOWEB_URL` | `https://onyx.testnets.gno.land` | Used for links in messages |
| `CHAIN_ID` / `RPC_URL` | `onyx-1` / Onyx RPC | Shown in the `gnokey` command the bot gives users |
| `SIGN_URL` | Bellcote's signing page, https://bellcote.vercel.app/sign/ | Page that signs calls with Adena. Bot buttons open it filled in. Set it empty to use gnoweb's call form instead. |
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
- **Alert format:** event names in words, short addresses and realm names,
  number formatting.
- **Telegram bot:** the `/start` card, commands, HTML escaping, button
  layout, the mute button flipping in place, and retry on 429, against a
  fake Telegram server.
- **Discord bot:** link codes in DMs and server channels, the permission
  check, private replies, embeds and buttons, the mute button, Discord's
  length limits and markdown escaping, against a fake Discord session.
- **State:** a Telegram-only state file from an earlier version is migrated
  to the new target format.
- **End to end:** the real `run()` against a fake indexer and a fake
  Telegram. It covers linking, a watch match, a notice, then a dropped stream
  with a notice missed while disconnected, which must arrive exactly once.
