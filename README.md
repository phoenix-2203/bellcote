# 🔔 Bellcote

**Gno.land rings when it's your turn.**

[Live realm](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v1) ·
[Sign with Adena](https://phoenix-2203.github.io/bellcote/) ·
[Relay](relay/README.md) ·
[How it compares](#how-it-compares) ·
[For realm authors](#as-a-realm-author)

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
🔔 Challenge created
tengen/v3 · you're the opponent

Game ID   23
Creator   g1xh3nh…8d6al
Size      9

Onyx · block 1,739,909 · watch #4
[ Open tengen/v3 ]  [ Inbox ]
[ 🔕 Mute tengen/v3 ]
```

That alert came from a Go-game realm with no Bellcote code in it. On
Telegram it's a card with buttons; on Discord it's an embed in the brass
colour of a bell. Notices from integrated realms add **Mark as read**,
which opens the on-chain `Ack` call with the ID filled in. **Mute**
asks how long (1 hour, 8 hours, 1 day or 1 week), silences that one app
in that one chat, and flips to **Unmute** in place.

## Status

| Part | State |
| --- | --- |
| `bell` realm (watches, notices, opt-in, rate limits, read receipts, channel links, gnoweb pages) | Written and tested against Gno `v1.8.1-rc.1`, the version Onyx runs |
| `questdemo` realm (example integration) | Written and tested end to end |
| Relay (indexer to Telegram and Discord) | Written and tested end to end against fake indexer and Telegram servers, using responses captured from the live Onyx indexer. Runs live on a server, delivering to Telegram and Discord. See [relay/README.md](relay/README.md) |
| Discord delivery | Live: `/bellcote` slash command with DM and server-channel linking. On 9 Dec 2026 a tengen `ChallengeCreated` alert reached a linked Discord channel and Telegram at the same moment |
| Alert design | Cards with buttons on Telegram, embeds on Discord, per-chat mute toggle, shared command replies |
| `bell/v1` | Live at block 1740297 with redesigned, actionable gnoweb pages (Mark read, Remove, Revoke). The relay follows v1 |
| Signing page | Live on GitHub Pages. On 9 Dec 2026 a fresh Adena wallet linked a Telegram chat with one approval, no terminal |
| Deployment to Onyx | Live: [bell/v1](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v1) (block 1740297) and [questdemo/v1](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v1) (block 1740308); first release [bell/v0](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v0) (block 1698313) and [questdemo/v0](https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v0) (block 1698321) |

## How it works

1. **A realm does something.** Either it already emits an event (no changes
   needed), or it calls `bell.Post(cross(cur), to, kind, title, link)`.
2. **Bellcote decides on chain who may reach whom.** For a notice, the sender
   is read from the VM with `cur.Previous()`, so one realm can never post as
   another and users cannot post at all. The recipient must have allowed that
   realm, and per-realm and per-recipient rate limits apply.
3. **The relay delivers.** It streams Bellcote's events and watched realms'
   events from the Onyx tx-indexer and sends them to the user's linked chat.
4. **The user acts**, and can acknowledge the notice on chain with `Ack(id)`.

## Signing without a terminal

Every action is one call to the realm, so Bellcote ships a small page that
signs them with [Adena](https://adena.app), the Gno.land browser wallet:
[phoenix-2203.github.io/bellcote](https://phoenix-2203.github.io/bellcote/).
Bot buttons open it with everything filled in (the link code, the notice to
mark read), it shows exactly what will be signed, adds the Onyx network to
Adena if needed, and needs one approval. The page is static, with no server
and no keys: [docs/index.html](docs/index.html).

**Setup is one approval.** The link card's main button links the chat and,
in the same transaction, adds watches on live Onyx apps that already
announce events about their users (Tengen challenges, Hearth perp
closes, Earmarked treasury reservations, Kite settlements, found by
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

## Using it

### As a user

| Call | What it does |
| --- | --- |
| `AddWatch(pkgPath, eventType, attrKey)` | Alert me when `pkgPath` emits `eventType`. Set `attrKey` to the event field holding your address (for example `recipient`) to only match events about you. |
| `RemoveWatch(id)` | Delete one of my watches |
| `Allow(pkgPath)` / `Revoke(pkgPath)` | Let a realm send me notices, or stop it |
| `Ack(id)` | Mark a notice as read (an on-chain read receipt) |
| `LinkChannel(sha256hex)` / `Unlink()` | Link a chat using a one-time code from the bot. Only the hash goes on chain. |

Your inbox page is `/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v0:u/<your address>`.

In Telegram send `/start`, `/inbox`, `/watch`, `/status`, `/watches`, `/unmute` or `/stop` (or tap the buttons under any reply); in
Discord use `/bellcote` with the same words.

### As a realm author

```go
import bell "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v0"

func Claim(cur realm, id uint64) {
	// ... your logic ...
	bell.Post(cross(cur), poster, "claim", "Your quest #12 was claimed", "/r/acme/quests:12")
}
```

`Post` returns `(id, error)` and never panics on a refused notice, so a user
who hasn't opted in can never break your transaction.
[questdemo](realm/questdemo/v0/questdemo.gno) is a complete example.

## Limits and costs

| Limit | Value |
| --- | --- |
| Title | 1-140 chars, one line |
| Kind | 1-32 chars of `a-z 0-9 _ -` |
| Link | empty, `https://...`, or a `/path` on gnoweb |
| Inbox | 50 newest notices per user; older ones are overwritten |
| Watches / allowed realms | 32 / 64 per user |
| Rate limits | 500 notices per realm and 20 per realm per recipient, per 1,000 blocks |

Storage on Gno.land costs 100 ugnot per byte, paid by whoever signs the
transaction. Measured in tests:

| Action | Storage added |
| --- | --- |
| A user's first `Allow` (creates their record) | about 3.3 KB |
| The first notice to a user | about 3.4 KB |
| Each later notice | about 0.8 KB |
| Notices after the inbox is full (50) | about 0 (the oldest is overwritten) |

So an integrating realm's user pays roughly 0.08 GNOT extra per notice on a
typical action. That's on testnet GNOT today, but worth knowing before mainnet.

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

## Run the tests

You need Go and the `gno` tool built from the Onyx tag:

```sh
git clone -b v1.8.1-rc.1 https://github.com/gnolang/gno.git
cd gno && go install ./gnovm/cmd/gno
export GNOROOT=$PWD
cd /path/to/bellcote/realm/bell/v0 && gno test -v .
cd ../../questdemo/v0 && gno test -v .
```

The empty `gnowork.toml` at the repo root lets `gno` find both packages locally.

## Deploy to Onyx

1. Get testnet GNOT from <https://faucet.gno.land> (choose Onyx).
2. Point the packages at your address namespace:
   `./scripts/set-namespace.sh g1youraddress`
3. Deploy the `bell` realm, then the demo:

```sh
gnokey maketx addpkg \
  -pkgpath "gno.land/r/g1youraddress/bell/v0" \
  -pkgdir realm/bell/v0 \
  -gas-fee 100000ugnot -gas-wanted 60000000 \
  -chainid onyx-1 -remote https://rpc.onyx.testnets.gno.land:443 \
  yourkey
```

Repeat with `-pkgpath ".../questdemo/v0" -pkgdir realm/questdemo/v0`. Deploying
`bell` used about 48.7M gas and `questdemo` about 10M. New packages on Onyx
start inactive until the chain's automatic approver type-checks and enables
them, which usually takes under a minute.

## Layout

```text
realm/bell/v0/          the deployed Bellcote realm, unit tests and filetests
realm/bell/v1/          the same realm with redesigned gnoweb pages
realm/questdemo/v0/     example integration with an end-to-end filetest
realm/questdemo/v1/     the example pointed at bell/v1
relay/                  Go service: indexer to Telegram and Discord (see relay/README.md)
docs/index.html         the signing page, served by GitHub Pages
docs/indexer-notes.md   live-verified indexer endpoints and queries
scripts/                namespace helper
gnowork.toml            lets gno resolve the local packages
```
