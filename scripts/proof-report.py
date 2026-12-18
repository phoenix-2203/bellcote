#!/usr/bin/env python3
"""Writes PROOF.md: every successful call to Bellcote's live realms on
Gno.land mainnet and the Onyx testnet, with its events and the storage deposit the chain charged or refunded,
newest version first, then earlier versions as history.

Reads only the public indexer, so anyone can rerun it and get the same table.
    python3 scripts/proof-report.py > PROOF.md
"""
import base64, json, urllib.request
from collections import Counter

MAINNET = ("Gno.land mainnet (gnoland-1)", "https://indexer.gno.land/graphql/query", "https://gno.land")
ONYX = ("Onyx testnet (onyx-1)", "https://indexer.onyx.testnets.gno.land/graphql/query", "https://onyx.testnets.gno.land")
NS = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"
OWNER = NS.split("/")[-1]
WUGNOT = "gno.land/r/gnoland/wugnot"

# chain, version, first block to look from, last block (payments to the
# owner are credited to the version that was live then), and a note.
VERSIONS = [
    (MAINNET, "v4", 2324000, None, "Live on mainnet since 16 Dec 2026 (deployed at block 2324071), from the same key as on testnet."),
    (ONYX, "v4", 1814300, None, "Testnet. Fixes from the 12 Dec review: strict path characters, no shared per-realm budget."),
    (ONYX, "v2", 1743000, 1791269, "History: the first full run, 10 Dec 2026."),
]

QUERY = """{ getTransactions(where:{ block_height:{gt:%d}, messages:{ value:{ MsgCall:{ pkg_path:{ eq:"%s" } } } } }) {
  hash block_height success gas_used
  messages { value { ... on MsgCall { func caller pkg_path args send } } }
  response { events {
    ... on GnoEvent { type pkg_path attrs { key value } }
    ... on StorageDepositEvent { bytes_delta fee_delta { denom amount } pkg_path }
    ... on StorageUnlockEvent { bytes_delta fee_refund { denom amount } pkg_path }
  } } } }"""


def fetch(indexer, pkg, since):
    body = json.dumps({"query": QUERY % (since, pkg)}).encode()
    req = urllib.request.Request(indexer, body, {"content-type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        data = json.load(r)
    if data.get("errors"):
        raise SystemExit(data["errors"])
    return data["data"]["getTransactions"] or []


def short(a):
    if a.startswith("g1") and len(a) > 20:
        return a[:8] + "…" + a[-5:]
    if a.startswith(NS + "/"):
        return a[len(NS) + 1:]
    return a[:12] + "…" if len(a) > 32 else a


def hexhash(h):
    return base64.b64decode(h).hex()


def name(pkg):
    parts = pkg.split("/")
    return "/".join(parts[-2:]) if parts[-1].startswith("v") and parts[-1][1:].isdigit() else parts[-1]


def collect(indexer, ver, since, until):
    rows = {}
    for pkg in (NS + "/bell/" + ver, NS + "/questdemo/" + ver, WUGNOT):
        for t in fetch(indexer, pkg, since):
            if until and t["block_height"] > until:
                continue
            calls = [m["value"] for m in t["messages"] if m["value"].get("func")]
            if not t["success"] or not calls:
                continue
            c = calls[0]
            if c.get("pkg_path") != pkg:
                continue  # the indexer can return unrelated calls when nothing matches
            if pkg == WUGNOT and (c["func"] != "Transfer" or (c.get("args") or [""])[0] != OWNER):
                continue  # only payments a Bellcote watch was waiting for
            rows[t["hash"]] = (t, c)
    return sorted(rows.values(), key=lambda x: x[0]["block_height"])


def storage(t):
    dep = ref = 0
    cells = []
    for e in t["response"]["events"]:
        if e.get("fee_delta"):
            dep += e["bytes_delta"]
            cells.append("+%d B (%s ugnot)" % (e["bytes_delta"], e["fee_delta"]["amount"]))
        elif e.get("fee_refund"):
            ref += abs(e["bytes_delta"])
            cells.append("−%d B (refund %s ugnot)" % (abs(e["bytes_delta"]), e["fee_refund"]["amount"]))
    return dep, ref, cells


out = ["# Bellcote on chain\n",
       "Every successful call to Bellcote's realms on Gno.land mainnet (gnoland-1) and the Onyx testnet (onyx-1), read back from the public indexer by "
       "`scripts/proof-report.py`. Storage figures are the chain's own storage-deposit events, not "
       "estimates: a positive number is a deposit, a negative one a refund.\n",
       "**Whose wallets these are.** These three addresses belong to the Bellcote builder, used to test:",
       "",
       "| Address | What it is |",
       "| --- | --- |",
       "| `g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5` | The deployer key (`bellcote`): owns the realms, posts quests |",
       "| `g1xh3nhsgp2w5cm6y5hddqwjkhqme3sqdny8d6al` | A second test key (`tester`): claims quests and sends test payments |",
       "| `g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04` | The builder's Adena browser wallet: tests linking with one approval |",
       "",
       "Every other address below is someone else.\n",
       "## Partner integrations on mainnet\n",
       "| App | What the builder did | Proof |",
       "| --- | --- | --- |",
       "| [Kini](https://kini-live.vercel.app/) (`gno.land/r/nym-kiniapp001/kini/v0`), articles whose claims update from chain data | Asked for per-fact alerts, then added a \"Tell me on Telegram or Discord\" button to every article and fact page that opens Bellcote's signing page with the fact's watch filled in. Bellcote shipped fixed-value watches for it the same day, with no realm change. | Watch #6 on one fact (`sandbox/v0:number`, block 2353177). The Kini builder set it to 11 (block 2353235) and back to 7 (2353256): both alerts arrived, while the `uses` fact that changed in the same transactions stayed quiet. Kini records the same test in [its own proof file](https://github.com/PugarHuda/kini/blob/main/PROOF.md). |\n",
       "| [Day 100](https://first100days.vercel.app/) (`gno.land/r/nym-finney001/day100`), a Gno.land 100-day celebration with Founding badges | Asked for an alert when a new Founding badge is claimed. Linked Telegram and added a fixed-value watch on `Claim` where `founding = true` (no change to Day 100's realm), His first link used a code that had expired, so he re-linked with a fresh one and the bot confirmed. Builders testing each other's apps: the team also tried Day 100. | 2355211 (link Telegram), 2355270 (watch), 2358278 and 2358303 (re-link Telegram) |\n",
       "## Community users on mainnet\n",
       "**Who these users are.** The builder met them on the Gno.land Discord; several of them seem to know each other. The team funded none of their wallets: all of their GNOT and GNS traces back to Coo's public gift campaigns, which anyone could claim. Five of these wallets claimed Coo campaign #2's 3 GNOT gifts (blocks 2350411–2350739), and three of them then pooled theirs into one wallet, `g1lgewvk…` (blocks 2350786–2350795), which later funded the quick tester. The Coo user claimed 3 GNS from campaign #3 (block 2351496) and passed it to the second user (block 2351941); `g1lgewvk…` claimed the Coo user's own campaign #4 (block 2351282). For gas, the Coo user sent the second user 0.8 GNOT (block 2351849) and the tester sent them 5 GNOT (block 2356646). So these wallets know each other; none of these transfers touch the three team wallets listed in PROOF.md.\n",
       "| Who | What they did | Blocks |",
       "| --- | --- | --- |",
       "| `g16gxau908jmksa3texp8fk5v3nzym2m6a8qfh3n`, a Coo user, 17 Dec 2026 | Linked Telegram, then followed their own Coo gift campaign #4 with two fixed-value watches (`Claimed` and `CampaignClosed` where `campaignId` = 4). Both alerts reached their Telegram when the gift was claimed (block 2351282) and the campaign closed (2351314). Coo itself made no change for this: Bellcote read its existing events. | 2351084, 2351266, 2351273 |",
       "| `g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk`, 17 Dec 2026 | Linked a chat and watched incoming GRC20 payments in one approval. At block 2351941 they received 3 GNS (GnoSwap's token) from the Coo user above, and the payment alert reached their chat: two community users, a token Bellcote has no special code for. Later they watched their pokes on Poke (block 2356562) and were poked by the quick tester below. | 2351897, 2351941, 2356562 |\n",
       "## Quick testers on mainnet\n",
       "A member of the same Discord community who came for a quick test.\n",
       "| Who | What they did | Blocks |",
       "| --- | --- | --- |",
       "| `g10qurq5a0ek6uhgax0pnw4atmj22q2nhgg8n4nc`, 17 Dec 2026 | Linked a chat with Payments, Crier, Tengen and \"Pokes from friends\" in one approval, then poked the second community user above with \"gm gm. its gno-ing time!\" on Poke, a demo realm with no Bellcote code that only emits `Poked`. The alert reached their Telegram, and they poked back with \"Hell yeah it is!\" (block 2356653). | 2356542, 2356573, 2356653 |\n"]

for (chain, indexer, web), ver, since, until, note in VERSIONS:
    rows = collect(indexer, ver, since, until)
    out.append("## bell/%s on %s\n" % (ver, chain))
    out.append("Realm: [%s](%s%s)\n" % (NS + "/bell/" + ver, web, (NS + "/bell/" + ver)[len("gno.land"):]))
    out.append(note + "\n")
    if not rows:
        out.append("No calls yet.\n")
        continue
    funcs = Counter(c["func"] for _, c in rows)
    events = Counter(e["type"] for t, _ in rows for e in t["response"]["events"] if "type" in e)
    dep = sum(storage(t)[0] for t, _ in rows)
    ref = sum(storage(t)[1] for t, _ in rows)
    out.append("In short: %d calls (%s); events %s; %d bytes deposited and %d refunded in all.\n" % (
        len(rows), ", ".join("%s ×%d" % kv for kv in sorted(funcs.items())),
        ", ".join("%s ×%d" % kv for kv in sorted(events.items())) or "none", dep, ref))
    out.append("| Block | Call | Caller | Events | Storage | Tx |")
    out.append("|---|---|---|---|---|---|")
    for t, c in rows:
        call = "%s.%s(%s)" % (name(c["pkg_path"]), c["func"], ", ".join(short(a) for a in (c.get("args") or [])))
        evs = [e["type"] for e in t["response"]["events"] if "type" in e]
        out.append("| %d | `%s` | %s | %s | %s | `%s` |" % (
            t["block_height"], call, short(c["caller"]), ", ".join(evs) or "–",
            "<br>".join(storage(t)[2]) or "–", hexhash(t["hash"])[:16] + "…"))
    out.append("\nFull hashes (hex):\n")
    for t, c in rows:
        out.append("- %d `%s` %s" % (t["block_height"], hexhash(t["hash"]), c["func"]))
    out.append("")
print("\n".join(out))
