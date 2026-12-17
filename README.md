<a id="top"></a>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/bellcote-logo-on-dark.svg">
    <img src="docs/brand/bellcote-logo.svg" height="64" alt="Bellcote">
  </picture>
</p>

<h3 align="center">Gno.land, on your lock screen.</h3>

<p align="center">
  Telegram and Discord alerts the moment an app on Gno.land needs you.<br>
  Even apps that never wrote a line of code for it.
</p>

<p align="center">
  <a href="https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"><img alt="Live on gnoland-1 mainnet" src="https://img.shields.io/badge/mainnet-gnoland--1-2E8B6E?style=flat-square"></a>
  <a href="https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"><img alt="Also on onyx-1" src="https://img.shields.io/badge/testnet-onyx--1-555?style=flat-square"></a>
  <a href="https://youtu.be/6fzTNyWH7b4"><img alt="Demo video, 2:55" src="https://img.shields.io/badge/demo-2%3A55%20video-E5512F?style=flat-square&logo=youtube&logoColor=white"></a>
  <a href="PROOF.md"><img alt="Proof on chain" src="https://img.shields.io/badge/proof-on%20chain-0A1310?style=flat-square"></a>
  <a href="LICENSE"><img alt="MIT licence" src="https://img.shields.io/badge/license-MIT-555?style=flat-square"></a>
</p>

<p align="center">
  <a href="https://t.me/BellcoteBot"><b>Try the Telegram bot</b></a> ·
  <a href="https://discord.com/oauth2/authorize?client_id=1580268547677102112&scope=bot+applications.commands&permissions=84992">Add to Discord</a> ·
  <a href="https://bellcote.vercel.app/">Website</a> ·
  <a href="https://youtu.be/6fzTNyWH7b4">Demo video</a> ·
  <a href="INTEGRATE.md">Integrate your app</a>
</p>

<p align="center">
  <img src="docs/img/hero-mainnet.png" width="860" alt="Three real Bellcote alerts on Gno.land mainnet: Coo gift claimed (an outside user, block 2,351,282), Kini number is now 7 (a partner integration, block 2,353,256), Poke you got poked (a quick tester, block 2,356,573)">
</p>

| | |
| --- | --- |
| **Live version** | `bell/v4` on Gno.land mainnet, deployed at block 2324071 from the same key as testnet: [gno.land/r/g1vnnne2…sra2cp5/bell/v4](https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4) |
| **Testnet (Onyx)** | [onyx.testnets.gno.land/r/g1vnnne2…sra2cp5/bell/v4](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4) |
| **Realm path** | `gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4` |

## Contents

- [For judges: 2 minutes](#for-judges-2-minutes) · [Traction on mainnet](#traction-on-mainnet) · [What an alert looks like](#what-an-alert-looks-like)
- [How it works](#how-it-works) · [What only Gno.land makes possible](#what-only-gnoland-makes-possible) · [How it compares](#how-it-compares)
- [Integrate your app](#integrate-your-app) · [For AI agents (MCP)](#for-ai-agents-mcp) · [Using it](#using-it)
- [Limits and costs](#limits-and-costs) · [Trust model](#trust-model) · [Security](#security)
- [Status](#status) · [Run the tests](#run-the-tests) · [Deploy](#deploy-to-mainnet) · [Roadmap](#roadmap) · [Versions](#versions)

## For judges: 2 minutes

1. **Link a chat.** Open [@BellcoteBot](https://t.me/BellcoteBot), send `/start`, tap **Link and set up alerts**, and approve once in [Adena](https://adena.app) on Gno.land mainnet. The page lists every call and the fee first. (No wallet? **Use the terminal** gives a gnokey command.)
2. **Make it ring.** Fastest with a friend: [watch your pokes](https://bellcote.vercel.app/sign/?action=pokes), then have them [poke you](https://bellcote.vercel.app/sign/?action=poke): "👉 Poke · You got poked" arrives in seconds, from a realm with no Bellcote code. Or send yourself a little wrapped GNOT from any other wallet; the payment watch from step 1 rings with the amount. For a realm notice, tap **✍️ Allow a realm** and approve the demo app `questdemo/v4`. Post a quest from one wallet and `Claim` it from another ([questdemo/v4](https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v4)); the quest's poster gets "Your quest was claimed" within seconds.
3. **Act on it.** Tap **Mark read** for an on-chain read receipt, or **🔕 Mute** to silence that app in this chat with no signature.
4. **Follow any app.** Send `/watch` and a realm path, like `/watch gno.land/r/nym-coogift777/coo`, and pick one of the events it has sent lately.
5. **Check the record.** Your inbox is [`/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4:u/<your address>`](https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4), and [PROOF.md](PROOF.md) lists the transactions behind every feature.

## Traction on mainnet

Live on mainnet since 16 Dec. Labels in [PROOF.md](PROOF.md) say who is who: **team** (the builder's wallets), **partner integration** (a builder who added Bellcote to their own app), **outside user** (came on their own, own wallet and gas) and **quick tester** (came for a quick test).

| What | Proof |
| --- | --- |
| **Kini integrated Bellcote.** A "Tell me on Telegram or Discord" button on every article and fact page opens a per-fact watch, built for Kini the same day it asked | A fact set to 11 and back to 7 rang twice (blocks 2353235, 2353256) while a second fact in the same transactions stayed quiet. Kini records it in [its own proof file](https://github.com/PugarHuda/kini/blob/main/PROOF.md) and features Bellcote in its demo video. On Onyx, Kini's `neighbours` realm imports `bell/v4` and reads its stats on chain |
| **Day 100's builder set it up** for new Founding badges | Linked Telegram and added a `founding = true` watch (blocks 2355211, 2355270) |
| **Outside users on an app that never integrated it** | A Coo gift sender followed campaign #4 and was pinged when it was claimed and closed (blocks 2351282, 2351314), then sent 3 GNS to a second outside user whose payment alert rang (block 2351941) |
| **People poking each other** on Poke, a demo app with no Bellcote code | A quick tester poked that second user ("gm gm. its gno-ing time!", block 2356573), the alert reached their Telegram, and they poked back (block 2356653) |
| **More teams, ready links** | Imprest, Coo, Guildhall, Ariadne and Lamplighter were each sent the exact watches that work on their realms today; [INTEGRATE.md](INTEGRATE.md) lets any builder do it alone |

Bellcote tells people when something on Gno.land needs them: a bounty was
claimed, an escrow milestone was approved, a vote opened. Alerts go to
Telegram, Discord, or an inbox page that the realm renders itself.

Gno realms can emit events, but nothing tells the person those events are
about. Node websockets offer no event subscriptions, and the only Telegram
alert tool in the ecosystem watches validators. So the poster of a bounty, the
other side of an escrow or a savings-circle member never hears that it's their
move. Bellcote fills that gap.

## What an alert looks like

```text
🎁 Coo · Gift claimed
Campaign #4

Recipient  g1lgewv…4k26c
Amount     1 GNOT
Claims     1 of 1
Block      2,351,282
[ Open Coo ]  [ Inbox ]
[ 🔕 Mute Coo ]
```

```text
📰 Kini · number is now 7
A fact you follow on Kini changed.

Source  nym-kiniapp001/sandbox/v0
Block   2,353,256
```

And as it reached an outside user's Telegram on mainnet, from a poke between two testers (block 2,356,573):

<img src="docs/img/poke-alert-mainnet.png" alt="Telegram alert: Poke · You got poked. g10qurq…8n4nc poked you: gm gm. its gno-ing time! Block 2,356,573, with Open Poke, Inbox and Mute Poke buttons" width="420">

All three came from apps with no Bellcote code in them, on mainnet. Alerts use the names people know (Coo, not `nym-coogift777/coo`), show amounts in GNOT, and leave out keys, hashes and empty fields. On
Telegram it's a card with buttons; on Discord it's an embed in the brass
colour of a bell. Notices from integrated realms add **Mark as read**,
which opens the on-chain `Ack` call with the ID filled in. **Mute**
asks how long (1 hour, 8 hours, 1 day or 1 week), silences that one app
in that one chat, and flips to **Unmute** in place.

## How it works

```mermaid
flowchart LR
    A["Any realm<br/>chain.Emit(…)"] -- "event that names you" --> I["Gno tx-indexer"]
    Q["Integrated realm<br/>bell.Post(cross(cur), …)"] -- "notice" --> B[("bell/v4<br/>opt-in · limits · watches<br/>inbox · read receipts")]
    U["You, in Adena<br/>one approval"] -- "link a chat · watch · allow" --> B
    B -- "Notice · WatchAdded · …" --> I
    I --> R["Bellcote relay"]
    R --> T["Telegram"]
    R --> D["Discord"]
    R --> W["Webhooks<br/>Slack · your backend"]
    B -. "inbox page on gnoweb" .-> G["gnoweb"]
```

1. **A realm does something.** Either it already emits an event (no changes
   needed), or it calls `bell.Post(cross(cur), to, kind, title, link)`.
2. **Bellcote decides on chain who may reach whom.** For a notice, the sender
   is read from the VM with `cur.Previous()`, so one realm can never post as
   another and users cannot post at all. The recipient must have allowed that
   realm, and per-realm and per-recipient rate limits apply.
3. **The relay delivers.** It streams Bellcote's events and watched realms'
   events from the Gno.land tx-indexer and sends them to the user's linked chat.
4. **The user acts**, and can acknowledge the notice on chain with `Ack(id)`.

## What only Gno.land makes possible

Bellcote is built around things other chains don't give you. Each row is live on mainnet.

| Gno.land feature | What Bellcote does with it |
|---|---|
| **The VM knows the calling realm** (`cur.Previous()` in crossing functions) | Every notice is stamped with the sending realm's path by the VM itself, never taken as an argument. No realm can pretend to be another, and users can't post at all. |
| **Events anyone can read** (`chain.Emit` + the indexer's attribute filters) | **Push alerts for apps that never imported Bellcote.** A watch names an event and the field that holds your address, or one value to follow. Coo, GNS and Poke rang real users on mainnet with no Bellcote code in them. |
| **One shared token package** (`gno.land/p/nt/grc20`) | Every GRC20 transfer goes through the same package, so **one watch catches payments in any token**. Amounts use each token's own decimals, and a look-alike of wrapped GNOT is named by its issuer so it can't pass for the real one. |
| **Rules live in the realm, readable by anyone** | Opt-in, rate limits, watches and chat links are realm state, not a server's database. The relay only delivers: it can't invent an alert, and any relay following `bell/v4` sees the same rules. That's how open relays will work. |
| **The caller's address comes from the VM** | Linking a chat stores only `sha256(code:address)`, bound to whoever signs. The chat ID never goes on chain, and a hash copied from someone else's transaction is useless. |
| **Storage deposits come back to whoever frees storage** | Dismissing and clearing notices refunds the user's deposit, measured on chain. A full inbox turns senders away instead of overwriting anything unread. |
| **Realms render their own pages** (`Render()` on gnoweb) | Every inbox is a page the realm draws itself, with Mark read and Revoke links. No website needed. |
| **Realms can import each other** | Kini's realm imports `bell/v4` and reads its live stats on chain, and any realm can notify a user with one call, `bell.Post`. |

## Signing without a terminal

Every action is one call to the realm, so Bellcote ships a small page that
signs them with [Adena](https://adena.app), the Gno.land browser wallet:
[bellcote.vercel.app/sign](https://bellcote.vercel.app/sign/).
Bot buttons open it with everything filled in (the link code, the notice to
mark read), it shows exactly what will be signed, adds the Onyx network to
Adena if needed, and needs one approval. The page is static, with no server
and no keys: [docs/index.html](docs/index.html).

**Setup is one approval.** The link card's main button links the chat and,
in the same transaction, adds watches on live Onyx apps that already
announce events about their users (Tengen challenges, Crier inbox
notices, ArisanKu pot wins, Hearth perp closes, found by
scanning the chain) and allows the demo realm. The page lists each one
with a tickbox.

**Phones.** On a phone the page signs through the Adena mobile app, using
the deep-link protocol Onbloc published (`adena://request`, connect then
sign-and-broadcast, with the reply coming back to the page). Adena's app
is still rolling out to the stores, so this path is tested against a
simulated wallet and will get its first real run when the app ships. Without
the app, the page says so and the one signing step happens on a computer,
with a link to copy.
Everything else happens in chat and works from a phone: alerts, `/inbox`
(the latest alerts and notices, with unread ones marked), `/watch`
(suggested apps), mutes and status. Buttons that need a signature are
marked ✍️; the rest never leave the chat, and "Mark all read" clears every
unread notice in one approval.

## Works with Crier

[Crier](https://github.com/codeswithroh/crier) is another Gnome Tavern entry: an on-chain inbox that realms write to, with deposit refunds and a web dashboard. Its push to phones is a Telegram bridge each user runs for themselves. Bellcote delivers it instead, with no change to Crier: every time `crier/v3` receives a notice it emits `Noticed` with the recipient in `to`, so a Bellcote watch on that event rings the recipient on Telegram or Discord, with an **Open Crier inbox** button. It's one of the suggested watches, and part of one-approval setup.

The two fit together: Crier is where notices live; Bellcote is the bell that tells you they're there, for Crier and for any other realm.

## How it compares

Notification tools for blockchains already exist. Here is what Bellcote
learned from them, and what it does differently on Gno.land.

| | Where "who may reach whom" is enforced | Works without changing the app | Built for |
| --- | --- | --- | --- |
| Push Protocol | Its own network and channels, with spam scoring | No: apps create a channel and send | Wallet inboxes on EVM chains; the team has since moved on to building its own L1 |
| Notifi | Its hosted service | No: apps integrate its SDK | One API for email, SMS, Telegram and Discord |
| WalletConnect / Reown Notify | Its hosted service | No: apps register and send | Notifications inside supporting wallets |
| Dialect | Its hosted service | No | Solana apps; alerts that let you act in place |
| Tenderly, OpenZeppelin Monitor | The operator's own config | Yes, for contracts you choose | Developers and security teams watching their own contracts |
| **Bellcote** | **On chain, in a Gno realm**: opt-in, rate limits, unforgeable sender | **Yes**: watch any realm's events, matched to your address | People using Gno apps, and the apps that want them back |

What carried over: users choose what reaches them (Push), one place to
manage many apps (Notifi), act from the alert itself (Dialect), and the
most common request in alert-bot reviews, a quick way to mute one noisy
source. What's new: the rules live in a realm anyone can read, and the
zero-integration watch means a user can start before any app adopts it.

## Integrate your app

**[INTEGRATE.md](INTEGRATE.md)** is the builder's guide: which of four paths fits your realm, the watch and allow links to give users (including fixed-value watches like Day 100's `founding=true` or one Kini fact), `bell.Post`, a copy-paste button, and testing on Onyx. Most integrations need no Bellcote code.

## For AI agents (MCP)

[`mcp/`](mcp/README.md) is an MCP server, so an agent like Claude can read a person's Bellcote inbox, watches and stats on Gno.land, and hand them one-approval links to set up an alert, allow a realm or poke a friend. It holds no keys: anything that changes the chain comes back as a link the person approves in Adena. Seven tools, unit-tested, and checked live against mainnet.

## Using it

### As a user

| Call | What it does |
| --- | --- |
| `AddWatch(pkgPath, eventType, attrKey)` | Alert me when `pkgPath` emits `eventType`. Set `attrKey` to the event field holding your address (for example `recipient`) to only match events about you, or `key:value` to follow one thing instead (for example `founding:true`). A value too long for a watch, or with a `/`, goes in as `key:` plus the first 32 hex digits of its SHA-256; the relay checks both. |
| `RemoveWatch(id)` | Delete one of my watches |
| `Allow(pkgPath)` / `Revoke(pkgPath)` | Let a realm send me notices, or stop it |
| `Ack(id)` | Mark a notice as read (an on-chain read receipt) |
| `LinkChannel(sha256hex)` / `Unlink()` | Link a chat using a one-time code from the bot. Only the hash goes on chain. |

Your inbox page is `/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4:u/<your address>`.

In Telegram send `/start`, `/inbox`, `/watch`, `/status`, `/watches`, `/unmute`, `/webhook` or `/stop` (or tap the buttons under any reply); in
Discord use `/bellcote` with the same words.

### Webhooks: Slack, a Discord channel, or your own backend

A linked chat can also send each of its alerts to a URL, so a team's Slack
or its own service hears about them too:

- Telegram: `/webhook https://hooks.slack.com/services/…`
- Discord: `/bellcote webhook url:https://…` (channel managers only)

The format follows the URL. A Slack incoming webhook gets a Slack message, a
Discord channel webhook gets an embed, and any other `https://` URL gets JSON:

```json
{"source": "bellcote", "network": "Gno.land Onyx", "address": "g1vnnne…a2cp5",
 "title": "💸 wugnot · Payment received", "context": "From g1xh3n…8d6al.",
 "fields": [{"name": "Amount", "value": "0.001 GNOT"}, {"name": "Block", "value": "1,789,035"}],
 "links": [{"label": "Open wugnot", "url": "https://onyx.testnets.gno.land/r/gnoland/wugnot"}],
 "sent_at": "2026-12-12T15:00:00Z"}
```

`/webhook` shows the current one (host only), `/webhook off` removes it, and
it goes away when the chat is unlinked. The URL stays in the relay, never on
chain.

### What rings, and what stays quiet

A chat follows one address, and Bellcote only rings for that address when
you asked it to:

- **It rings** when an event names your address in a field you watch (a
  payment *to* you, a challenge where you're the opponent), or when an app
  you allowed sends you a notice.
- **It stays quiet** for what you do yourself. Wrapping GNOT, sending a
  payment or posting a quest from your own key changes your account, but
  nobody did anything *to* you, so there's nothing to tell you.
- **It stays quiet** for other addresses. Activity on a second key you own
  only rings in a chat linked to that key.

Want an alert for something it doesn't cover by default, such as your own
deposits? Add a watch for that event (`/watch`, or "Add a watch").

### As a realm author

```go
import bell "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"

func Claim(cur realm, id uint64) {
	// ... your logic ...
	bell.Post(cross(cur), poster, "claim", "Your quest #12 was claimed", "/r/acme/quests:12")
}
```

`Post` returns `(id, error)` and never panics on a refused notice, so a user
who hasn't opted in can never break your transaction.
[questdemo](realm/questdemo/v4/questdemo.gno) is a complete example. Use `bell/v4`: it's the release the hosted relay follows (`bell/v1` and `bell/v0` stay on chain as history). `Post` returns `ErrInboxFull` when a user's inbox is full of unread notices: nothing they haven't read is ever overwritten.

## Limits and costs

| Limit | Value |
| --- | --- |
| Title | 1-140 chars, one line |
| Kind | 1-32 chars of `a-z 0-9 _ -` |
| Link | empty, `https://...`, or a `/path` on gnoweb |
| Inbox | 50 notices per user. Unread notices are never overwritten: when all 50 are unread, new ones are refused and the user gets one reminder a day. Read notices make room, oldest first |
| Unread per realm | One realm can hold at most 20 unread notices in an inbox (from v3) |
| Watches / allowed realms | 32 / 64 per user |
| Rate limit | 20 notices per realm per recipient, per 1,000 blocks. From v4 there is no shared limit per realm, so no one can use up a realm's budget for everyone else |

Storage on Gno.land costs 100 ugnot per byte, paid by whoever signs the
transaction. Measured in tests:

| Action | Storage added |
| --- | --- |
| A user's first `Allow` (creates their record) | about 3.3 KB |
| The first notice to a user | about 3.4 KB |
| Each later notice | about 0.8 KB |
| A notice when the inbox is full | refused, unless a read notice can make room; then about 0 (the read notice it replaces is freed) |

Those test figures are for v1. On chain, the storage events in
[PROOF.md](PROOF.md) give the real figures. v4 matches v2 (Dismiss refunded
233 bytes and ClearRead 197 on both). On v2, notice #1 to a user who already had a record
added 595 bytes (59,500 ugnot) to `bell/v2`, notice #2 added 228 bytes, and
`Allow` for a new user added 7,035 bytes. `Dismiss` refunded 233 bytes and
`ClearRead` 197 bytes, straight back to the user. So an integrating realm's user pays a few hundredths
of a GNOT per notice on a typical action. That's on testnet GNOT today, but worth knowing before mainnet.

## Trust model

- **On chain** (the realm): who may message whom, rate limits, read receipts, watches and chat links. Anyone can read and verify this.
- **Off chain** (the relay): turning events into chat messages. The relay can't forge an alert, because every alert is built from an event the VM emitted, with its sender set by the VM. It could fail to deliver one, so the inbox on gnoweb is always the record.
- **One relay today.** The hosted relay is one operator. If it's down, alerts wait: when it comes back it catches up from its saved block and delivers what's still recent (older events update state without ringing). You'd notice by a quiet chat while your inbox page shows new notices, and `/status` will answer again once it's back.
- **No shared budget per realm (from v4).** Each recipient has their own limit of 20 notices per realm per 1,000 blocks, plus the cap of 20 unread per realm. There's deliberately no realm-wide limit: one person with many wallets could use it up and silence the realm for everyone. The trade-off is that a realm may notify many opted-in users at once; each of them chose to allow it, and whoever signs pays the storage.
- **Nothing is locked to the hosted relay.** Watches, chat links and inboxes live in the realm, keyed by address, not in the relay's database. Another relay following `bell/v4` sees the same watches and the same notices; it only needs its own bot tokens and the chats linked through those bots. That's the path to open relays on the roadmap: several operators, and users pick one.
- **Run your own.** The relay is one Docker container (see [relay/README.md](relay/README.md)). Point it at `bell/v4`, give it your own bot tokens, and it rebuilds its state from the chain. Several relays can follow the same realm at once; each delivers to the chats linked through its own bots.

## Security

- **No forged senders.** The sender of a notice is `cur.Previous().PkgPath()`.
  It isn't a parameter, so there is nothing to forge (threat class 2 in Gno's
  security taxonomy).
- **Opt-in by default.** No realm reaches a user who hasn't allowed it.
- **No internal pointers leave the realm.** Read functions return copies.
- **Escaped output.** Titles and paths are escaped before rendering. Links
  are restricted to `https://` or gnoweb paths, with characters that could
  break out of markdown refused.
- **Watched events can't be spoofed.** The indexer's `pkg_path` on an event is
  set by the VM, not by the emitter.
- **Chat IDs stay off chain.** Linking stores only a sha256 hash.
- **Webhooks can't reach inside a network.** Only `https://` on port 443,
  no user info, and the address is checked at connect time, so loopback,
  private, link-local and carrier-NAT addresses are refused even when a
  public name points at them. Redirects aren't followed.
- **Links can't be hijacked.** The bot's one-time code stays secret; what goes on chain is `sha256(code:address)`, and the relay only accepts it from that address. A hash copied from someone else's pending transaction is useless.

## Status

<details>
<summary>Every part, its state and where it's deployed (click to expand)</summary>

| Part | State |
| --- | --- |
| `bell` realm (watches, notices, opt-in, rate limits, read receipts, channel links, gnoweb pages) | Written and tested against Gno `v1.8.1-rc.1`, the version Onyx runs |
| `questdemo` realm (example integration) | Written and tested end to end |
| Relay (indexer to Telegram and Discord) | Written and tested end to end against fake indexer and Telegram servers, using responses captured from the live Onyx indexer. Runs live on a server, delivering to Telegram and Discord. See [relay/README.md](relay/README.md) |
| Discord delivery | Live: `/bellcote` slash command with DM and server-channel linking. On 9 Dec 2026 a tengen `ChallengeCreated` alert reached a linked Discord channel and Telegram at the same moment |
| Alert design | Cards with buttons on Telegram, embeds on Discord, per-chat mute toggle, shared command replies |
| `bell/v4` | Live at block 1814324 (enabled by Onyx's package check on 13 Dec); the relay and site follow it. v4 fixes two findings from an outside review on 12 Dec: realm paths may only hold package-path characters (a crafted path could add a link to the public senders page), and there's no shared per-realm budget anyone could use up. See [Versions](#versions) |
| `bell/v3` | Live at block 1791270, kept on chain. Don't use it for new integrations: it lacks the v4 fixes. v3 is v2 hardened before mainnet: one realm can hold at most 20 unread notices in an inbox, so it can't crowd out other senders, and links refuse every control character |
| `bell/v2` | Live at block ~1743590, kept on chain. It introduced about 144 bytes per extra notice (v1: about 826), a full inbox turns senders away instead of overwriting unread notices, Dismiss / Mark all read / Clear read, payment alerts on any GRC20 token, sender stats and JSON getters |
| `bell/v1` | Live at block 1740297 with redesigned, actionable gnoweb pages (Mark read, Remove, Revoke). Kept on chain |
| `poke/v1` (demo app) | Live on mainnet at block 2354865: poke a friend with a short message. It has no Bellcote code and only emits `Poked`, so it shows the no-integration path end to end. One poke per pair every 30 blocks |
| Signing page | Live at [bellcote.vercel.app/sign/](https://bellcote.vercel.app/sign/). On 9 Dec 2026 a fresh Adena wallet linked a Telegram chat with one approval, no terminal |
| Proof on chain | Every call to the live `bell/v4` and `questdemo/v4`, with its events and the chain's storage-deposit figures, is in [PROOF.md](PROOF.md), generated from the public indexers by `scripts/proof-report.py`: mainnet first, then Onyx, then v2's first full run as history. On 17 Dec the first partner integration went live: Kini added a Bellcote button to every article and fact page, and a test on one fact rang twice (blocks 2353235 and 2353256) while a second fact changed in the same transactions stayed quiet. The first outside users arrived the same day: a Coo gift sender followed their own campaign with fixed-value watches on an app that made no change for Bellcote (both alerts arrived), then sent 3 GNS to a second outside user, whose payment alert rang too. On 16 Dec 2026 the first mainnet notice rang: a `questdemo/v4` Claim at block 2330551 posted "Your quest #1 was claimed" through `bell/v4`, delivered to Telegram and Discord. On 14 Dec 2026 a `questdemo/v4` Claim posted a notice through `bell/v4`, then `Ack`, `Dismiss` (refunding 233 bytes) and `ClearRead` (refunding 197 bytes) ran. PROOF.md labels every wallet: the builder's own, partner builders, outside users and quick testers |
| Deployment to Onyx | Live: [bell/v4](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4) and [questdemo/v4](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v4) (block 1814324); earlier [bell/v3](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v3) (block 1791270), [bell/v2](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v2) and [questdemo/v2](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v2) (block 1743590), [bell/v1](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v1) (block 1740297) and [questdemo/v1](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v1) (block 1740308); first release [bell/v0](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v0) (block 1698313) and [questdemo/v0](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v0) (block 1698321) |

</details>

## Run the tests

You need Go and the `gno` tool built from the Onyx tag:

```sh
git clone -b v1.8.1-rc.1 https://github.com/gnolang/gno.git
cd gno && go install ./gnovm/cmd/gno
export GNOROOT=$PWD
cd /path/to/bellcote/realm/bell/v4 && gno test -v .
cd ../../questdemo/v4 && gno test -v .
cd ../../poke/v1 && gno test -v .
```

The empty `gnowork.toml` at the repo root lets `gno` find both packages locally.

## Deploy to Onyx

1. Get testnet GNOT from <https://faucet.gno.land> (choose Onyx).
2. Point the packages at your address namespace:
   `./scripts/set-namespace.sh g1youraddress`
3. Deploy the `bell` realm, then the demo:

```sh
gnokey maketx addpkg \
  -pkgpath "gno.land/r/g1youraddress/bell/v4" \
  -pkgdir realm/bell/v4 \
  -gas-fee 200000ugnot -gas-wanted 100000000 \
  -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
  yourkey
```

Repeat with `-pkgpath ".../questdemo/v4" -pkgdir realm/questdemo/v4`. Or run `NETWORK=testnet ./scripts/deploy.sh`, which does both. Deploying
`bell/v1` used about 56.3M gas and `questdemo/v2` about 10M. New packages on Onyx
start inactive until the chain's automatic approver type-checks and enables
them, which usually takes under a minute.

## Deploy to mainnet

Mainnet (`gnoland-1`) runs the same code at the same paths. Every package the
realms import is already there. With the key that deployed on testnet:

```sh
./scripts/deploy-mainnet.sh      # checks the balance, deploys bell/v4 and questdemo/v4
```

It needs about 9 GNOT: storage is 100 ugnot per byte, about 6.5 GNOT for
`bell` and 1.5 for `questdemo`, plus well under 1 GNOT in fees. Then switch
the relay with `NETWORK=mainnet` and the deploy height as `START_HEIGHT`. It
reads `rpc.gno.land` and `indexer.gno.land`, and keeps a separate state file,
so testnet links don't carry over. The site and signing page serve both
chains from `docs/config.js`; `live` picks the default, and `?net=gnoland-1`
or `?net=onyx-1` in a link chooses one. The bots only offer catalog apps that
are deployed on the chain they serve.

## Roadmap

| When | What |
| --- | --- |
| **Now** | Live on Gno.land mainnet and Onyx as `bell/v4`: Telegram, Discord, webhooks for Slack and team backends, linking with one Adena approval |
| **Dec 2026** | ✅ Gno.land mainnet: the same code from the same key, deployed 16 Dec at block 2324071 |
| **Jan 2027** | More partner apps. Kini and Day 100 started during the hackathon; next are the teams already sent ready links (Guildhall, Ariadne, Imprest, Coo, Lamplighter), with [INTEGRATE.md](INTEGRATE.md) for anyone else |
| **Q1 2027** | App registry: realms list the events they emit and who they name, so Bellcote can offer them to users without a hand-written catalog |
| **Q2 2027** | Open relays: anyone can run a relay and users pick one, so delivery doesn't depend on a single operator |

## Versions

<details>
<summary>v0 to v4, what each changed (click to expand)</summary>

Realms can't be changed once deployed, so each fix ships under a new path and
the older ones stay on chain. Only the newest is live: the relay, the site
and the bot all follow it.

| Version | Onyx block | What changed |
| --- | --- | --- |
| `bell/v4` (live) | 1814324 | Strict package-path characters in `Allow` and `AddWatch`, and no link for an unclean path; allowing a realm no longer lists it as a sender; no shared per-realm budget. From an outside review on 12 Dec |
| `bell/v3` | 1791270 | At most 20 unread notices per realm in an inbox; links refuse control characters |
| `bell/v2` | ~1743590 | Cheaper notices, a full inbox refuses instead of overwriting, Dismiss / Mark all read / Clear read, watches on shared packages (payments in any GRC20 token) |
| `bell/v1` | 1740297 | Actionable gnoweb pages |
| `bell/v0` | | The first version |

</details>

## Layout

```text
realm/bell/v4/          the live Bellcote realm, unit tests and filetests (v0 to v3 kept for history)
realm/questdemo/v4/     example integration with an end-to-end filetest
realm/poke/v1/          Poke: a tiny app with no Bellcote code, only a Poked event
realm/bell/v1/          the previous release, kept on chain
realm/bell/v0/          the first release (same logic, plainer pages), kept as history
realm/questdemo/v0/     the example for bell/v0
relay/                  Go service: indexer to Telegram and Discord (see relay/README.md)
mcp/                    MCP server for AI agents (see mcp/README.md)
docs/index.html         the website (Tower, Inbox, Builders), served by Vercel
docs/sign/              the signing page
docs/config.js          which realm and bots the site and signing page use
tests/browser/          Playwright tests for both pages
docs/indexer-notes.md   live-verified indexer endpoints and queries
scripts/                namespace helper
gnowork.toml            lets gno resolve the local packages
```

## How this was built

Bellcote was built during Gnome Tavern with an AI coding assistant (Claude), which is why commits carry a `Co-Authored-By` line. The author chose the idea, directed the design, deployed every package and ran the live tests on Onyx; the code, tests and measurements here are reproducible from the repo and the chain.

## License

[MIT](LICENSE).
