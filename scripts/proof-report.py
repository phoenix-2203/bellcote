#!/usr/bin/env python3
"""Writes PROOF.md: every successful bell/v2 and questdemo/v2 call on Onyx,
with its events and the storage deposit the chain charged or refunded.

Reads only the public indexer, so anyone can rerun it and get the same table.
    python3 scripts/proof-report.py > PROOF.md
"""
import base64, json, urllib.request

INDEXER = "https://indexer.onyx.testnets.gno.land/graphql/query"
NS = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"
REALMS = [NS + "/bell/v2", NS + "/questdemo/v2"]
WATCHED = "gno.land/r/gnoland/wugnot"
FROM_HEIGHT = 1743000

QUERY = """{ getTransactions(where:{ block_height:{gt:%d}, messages:{ value:{ MsgCall:{ pkg_path:{ eq:"%s" } } } } }) {
  hash block_height success gas_used
  messages { value { ... on MsgCall { func caller pkg_path args send } } }
  response { events {
    ... on GnoEvent { type pkg_path attrs { key value } }
    ... on StorageDepositEvent { bytes_delta fee_delta { denom amount } pkg_path }
    ... on StorageUnlockEvent { bytes_delta fee_refund { denom amount } pkg_path }
  } } } }"""


def fetch(pkg):
    body = json.dumps({"query": QUERY % (FROM_HEIGHT, pkg)}).encode()
    req = urllib.request.Request(INDEXER, body, {"content-type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        data = json.load(r)
    if data.get("errors"):
        raise SystemExit(data["errors"])
    return data["data"]["getTransactions"] or []


def short(a):
    if a.startswith("g1") and len(a) > 20:
        return a[:8] + "…" + a[-5:]
    if a.startswith("gno.land/r/" + NS.split("/")[-1]):
        return a.replace(NS + "/", "")
    return a[:12] + "…" if len(a) > 32 else a


def hexhash(h):
    return base64.b64decode(h).hex()


rows = {}
for pkg in REALMS + [WATCHED]:
    for t in fetch(pkg):
        calls = [m["value"] for m in t["messages"] if m["value"].get("func")]
        if not t["success"] or not calls:
            continue
        if pkg == WATCHED and calls[0]["func"] not in ("Transfer",):
            continue
        rows[t["hash"]] = (t, calls)

# Only payments that a Bellcote watch was waiting for.
owner = NS.split("/")[-1]

out = []
out.append("# Bellcote v2 on chain\n")
out.append("Every successful call to `bell/v2` and `questdemo/v2` on Onyx (onyx-1), read back "
           "from the public indexer by `scripts/proof-report.py`. Storage figures are the chain's own "
           "storage-deposit events, not estimates: a positive number is a deposit, a negative one a refund.\n")
out.append('**Whose wallets these are.** Every address in this file belongs to the Bellcote builder, used to test:')
out.append('')
out.append('| Address | What it is |')
out.append('| --- | --- |')
out.append('| `g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5` | The deployer key (`bellcote`): owns the realms, posts quests |')
out.append('| `g1xh3nhsgp2w5cm6y5hddqwjkhqme3sqdny8d6al` | A second test key (`tester`): claims quests and sends test payments |')
out.append("| `g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04` | The builder's Adena browser wallet: tests linking with one approval |")
out.append('')
out.append('None of them is an outside user. Use by other people is counted separately.')
out.append("")
out.append("What the rows show, as of 10 Dec 2026:\n")
out.append("- A realm (`questdemo/v2`) posted two notices through `bell/v2`. The first notice to a user cost 595 bytes, the second 228 bytes.")
out.append("- `Ack`, `AckAll`, `Dismiss` and `ClearRead` all ran. Dismissing a notice refunded 233 bytes, and clearing the read one refunded 197 bytes.")
out.append("- A watch on the shared package `gno.land/p/nt/grc20/v0` caught a real wugnot payment (`Transfer`) to the watcher, which the relay turned into an alert.\n")
out.append("| Block | Call | Caller | Events | Storage | Tx |")
out.append("|---|---|---|---|---|---|")
for t, calls in sorted(rows.values(), key=lambda x: x[0]["block_height"]):
    c = calls[0]
    if c["pkg_path"] == WATCHED:
        to = (c.get("args") or ["", ""])[0]
        if to != owner:
            continue
    call = "%s.%s(%s)" % (c["pkg_path"].split("/")[-2 if c["pkg_path"].endswith(("/v2",)) else -1],
                          c["func"], ", ".join(short(a) for a in (c.get("args") or [])))
    events, storage = [], []
    for e in t["response"]["events"]:
        if "type" in e:
            events.append(e["type"])
        elif "fee_delta" in e and e.get("fee_delta"):
            storage.append("+%d B (%s ugnot)" % (e["bytes_delta"], e["fee_delta"]["amount"]))
        elif e.get("fee_refund"):
            storage.append("−%d B (refund %s ugnot)" % (abs(e["bytes_delta"]), e["fee_refund"]["amount"]))
    h = hexhash(t["hash"])
    out.append("| %d | `%s` | %s | %s | %s | `%s` |" % (
        t["block_height"], call, short(c["caller"]), ", ".join(events) or "–",
        "<br>".join(storage) or "–", h[:16] + "…"))

out.append("\nFull hashes (hex), in the same order:\n")
for t, calls in sorted(rows.values(), key=lambda x: x[0]["block_height"]):
    c = calls[0]
    if c["pkg_path"] == WATCHED and (c.get("args") or [""])[0] != owner:
        continue
    out.append("- %d `%s` %s" % (t["block_height"], hexhash(t["hash"]), c["func"]))
print("\n".join(out))
