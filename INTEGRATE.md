# Integrate Bellcote

Bellcote sends your users a Telegram or Discord message within seconds when your realm does something they care about: their turn, a claim, an approval, a payment. This guide is all you need. You don't have to ask anyone, and most integrations need no Bellcote code at all.

Bellcote is live on Gno.land mainnet (`gnoland-1`) and the Onyx testnet (`onyx-1`), at the same path on both:

```
gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4
```

## Pick your path

| Your realm… | What you do | Example |
|---|---|---|
| emits events that name the user's address | Nothing. Give users a watch link. | Imprest: `RequestFiled` names `owner` |
| emits events that name something else (a realm, an ID, a flag) | Nothing. Give users a watch link with a fixed value. | Day 100: `founding=true`. Kini: one `fact` |
| emits no events yet | Add a few `chain.Emit` lines. No import. | `chain.Emit("YourTurn", "game", id, "player", next.String())` |
| wants notices in an on-chain inbox with read receipts | Call `bell.Post` (one line) | questdemo: "Your quest #4 was claimed" |

Before any of this, each user links a chat once: they send `/start` to [@BellcoteBot](https://t.me/BellcoteBot) on Telegram, or `/bellcote link` on Discord, and approve once in Adena.

## 1. Events that name the user

Bellcote can watch any realm's events. A watch says: "tell me when this realm emits this event and this field is my address".

Give your users this link, with your values filled in:

```
https://bellcote.vercel.app/sign/?action=watch&pkg=YOUR_REALM&event=YOUR_EVENT&attr=FIELD
```

`FIELD` is the event attribute that holds the user's address, such as `owner`, `to`, `opponent` or `winner`. The user approves once in Adena, and from then on only events naming them reach their chat.

Example (Imprest owners hear about every request a card files):

```
https://bellcote.vercel.app/sign/?action=watch&pkg=gno.land/r/g1t2tz2fpa4xkmssp9ejdls095x539t0mzy5tmmu/imprest&event=RequestFiled&attr=owner
```

Leave `attr` out to get every one of those events, whoever it names.

## 2. Follow one thing (a fixed value)

When the event doesn't name the user, a watch can match a field against a fixed value instead. Add `value`:

```
https://bellcote.vercel.app/sign/?action=watch&pkg=YOUR_REALM&event=YOUR_EVENT&attr=FIELD&value=VALUE
```

Examples:

- Day 100, a new Founding badge:
  `…&pkg=gno.land/r/nym-finney001/day100&event=Claim&attr=founding&value=true`
- Day 100, someone voted for my realm:
  `…&pkg=gno.land/r/nym-finney001/day100&event=Claim&attr=favorite&value=gno.land/r/me/myrealm`
- Kini, one fact changed:
  `…&pkg=gno.land/r/nym-kiniapp001/kini/v0&event=FactChanged&attr=fact&value=gno.land/r/nym-kiniapp001/pools/v0:gns-per-gnot`

- Lamplighter, my job ran:
  `…&pkg=gno.land/r/g1zjumaghw5cgzhyj46eygvd452p6the6n56dppx/lamplighter/registry/v2&event=JobExecuted&attr=id&value=JOB_ID`
- Lamplighter, my job was refilled:
  `…&pkg=gno.land/r/g1zjumaghw5cgzhyj46eygvd452p6the6n56dppx/lamplighter/registry/v2&event=JobFunded&attr=id&value=JOB_ID`

Pass the plain value and URL-encode it. If it fits in a watch (64 characters in all, letters, digits and `_ . : -`), it's stored as `FIELD:VALUE`. If not (a realm path, a long key), the page stores `FIELD:` plus the first 32 hex digits of its SHA-256, and the relay matches that. You don't need to compute anything.

### When the event you need doesn't exist yet: emit it from your own realm

A deployed realm can't change, but the realm that uses it can. Lamplighter's registry has no low-balance event, so a job's own realm can make one in its callback with the registry's exported getters:

```go
func OnRun(cur realm, id uint64) {
	// ... the job's work ...
	if registry.Balance(id) < 5*registry.Reward(id) {
		chain.Emit("JobLowBalance", "id", strconv.FormatUint(id, 10))
	}
}
```

A fixed-value watch on that realm's `JobLowBalance` with `attr=id` then sends the owner an alert before the job runs dry, with no change to the registry. The same pattern works for any immutable realm whose getters are exported.

## 3. No events yet: add a few

Events are the cheapest way in, and indexers and other tools benefit too. Put the user's address in a field and name the moment:

```go
chain.Emit("ChallengeCreated", "game", id, "opponent", opponent.String())
chain.Emit("MovePlayed", "game", id, "next", next.String())
chain.Emit("Settled", "id", id, "paid", to.String())
```

Then give users the link from section 1. Field names are up to you. Bellcote shows them in the alert, so readable names (`opponent`, `next`, `paid`) make readable alerts.

## 4. Notices in an inbox: `bell.Post`

For notices that wait in the user's on-chain inbox until read, and leave a read receipt you can see:

```go
import bell "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"

id, err := bell.Post(cross(cur), user, "claim", "Your quest #4 was claimed", "/r/you/app:4")
```

- `kind`: up to 32 characters of `a-z 0-9 _ -`
- `title`: up to 140 characters, one line
- `link`: up to 256 characters, a gnoweb path or URL, no spaces or quotes (optional)
- The sender is your realm, set by the VM, so nobody can post as you.
- `Post` never panics. It returns an error if the notice is refused, so your own transaction still goes through.

Users must allow your realm first. That's one approval:

```
https://bellcote.vercel.app/sign/?action=allow&realm=YOUR_REALM
```

Limits that protect users: 20 notices per window from one realm to one user, and at most 20 unread from one realm in a user's inbox. Nothing unread is ever overwritten.

## Users can also find you themselves

A user can send `/watch gno.land/r/your/realm` (or a gno.land link to it) to the bot, or `/bellcote watch realm:` on Discord. They get one button to the Watch form with your realm filled in, and the form lists the events you've emitted lately, each with the field that names them. So even without a button on your site, your realm path is enough.

## A button for your site

```html
<a href="https://bellcote.vercel.app/sign/?action=watch&pkg=YOUR_REALM&event=YOUR_EVENT&attr=FIELD"
   target="_blank" rel="noopener">🔔 Get alerts on Telegram or Discord</a>
```

Or in your realm's `Render` (gnoweb markdown):

```markdown
[🔔 Get alerts on Telegram or Discord](https://bellcote.vercel.app/sign/?action=watch&pkg=YOUR_REALM&event=YOUR_EVENT&attr=FIELD)
```

## Link reference

| Parameter | Used with | Meaning |
|---|---|---|
| `action` | always | `watch`, `allow`, `quest`, `claim`, `link` and more |
| `pkg` | `watch` | your realm or package path |
| `event` | `watch` | the event type, as emitted |
| `attr` | `watch` | the field to match (optional) |
| `value` | `watch` | a fixed value for that field (optional; empty means the user's address) |
| `realm` | `allow` | the realm allowed to `bell.Post` to the user |
| `net` | any | `onyx-1` to use the testnet; mainnet is the default |

The page shows every call and the fee before Adena asks, so users see exactly what they sign.

## Test it on Onyx first

Add `&net=onyx-1` to any link, deploy your realm to Onyx, and use the [faucet](https://faucet.gno.land) for gas. Same paths, same bot.

## Questions

Open an issue on [GitHub](https://github.com/phoenix-2203/bellcote/issues), or tag `ph0enix` in the Gno.land Discord with your realm path.
