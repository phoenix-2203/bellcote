import json, re, sys
from urllib.parse import urlparse
from playwright.sync_api import sync_playwright
import onyx_default  # noqa: F401  pins the default network to Onyx
PAGE = "http://localhost:8766/sign/index.html"
REALM_PATH = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"
links = open("/tmp/pwtest/links.txt").read().split("\n")
def local(u):
    pu = urlparse(u); return PAGE + "?" + pu.query + ("#" + pu.fragment if pu.fragment else "")
MOCK = """
window.__calls = []; window.__chain = %s; window.__reject = %s;
window.adena = {
  AddEstablish: async (n, c) => { __calls.push(['AddEstablish', c]); return {status:'success', type:'CONNECTION_SUCCESS'}; },
  AddNetwork: async (n) => { __calls.push(['AddNetwork', n]); return {status:'success'}; },
  SwitchNetwork: async (c) => { __calls.push(['SwitchNetwork', c]); window.__chain = c; return {status:'success'}; },
  GetAccount: async () => ({status:'success', data:{address:'g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04', chainId: window.__chain}}),
  DoContract: async (tx) => { __calls.push(['DoContract', tx]); return window.__reject ? {status:'failure', message:'User rejected the transaction.'} : {status:'success', data:{height:'1741200'}}; },
};
"""

IDX = "https://indexer.onyx.testnets.gno.land/graphql/query"
ME = "g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04"
HEARTH = "gno.land/r/g1rjw4nel8mu4x90nxe5prl78x04q64vs2ukfmmf/hearth/perp"
TENGEN = "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3"
def ev(pkg, typ, **kv): return {"type": typ, "pkg_path": pkg, "attrs": [{"key": k, "value": v} for k, v in kv.items()]}
def idx_handler(route):
    q = json.loads(route.request.post_data)["query"]
    if "MsgCall" in q:  # the page looking for a signed call: nothing landed
        return route.fulfill(status=200, headers={"access-control-allow-origin": "*", "content-type": "application/json"}, body=json.dumps({"data": {"getTransactions": []}}))
    if "attrs: {value" not in q:
        evs = [ev(HEARTH, "PositionClosed", id="1", trader="g1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", pnl="5")] * 3 + [ev(HEARTH, "PositionOpened", id="2", trader="g1bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")] + \
              [ev(HEARTH, "<script>x</script>", who=ME), ev(HEARTH, "Funding", rate="0.01"), ev(TENGEN, "Elsewhere", p=ME)]
    else:
        evs = [ev(TENGEN, "ChallengeCreated", gameID="23", opponent=ME)] * 3 + [ev("gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4", "WatchAdded", owner=ME), ev(HEARTH, "PositionClosed", trader=ME), ev(HEARTH, "bad key", **{"x y": ME})]
    route.fulfill(status=200, headers={"access-control-allow-origin": "*", "content-type": "application/json"}, body=json.dumps({"data": {"getTransactions": [{"response": {"events": [e]}} for e in evs]}}))

results = []
def check(name, cond, detail=""):
    results.append((name, bool(cond), detail)); print(("PASS " if cond else "FAIL ") + name + ("" if cond else "  -> " + str(detail)))
PHONE = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148"
with sync_playwright() as p:
    b = p.chromium.launch()
    def page(url, chain="'onyx-1'", reject="false", ua=None, adena=True, dark=False):
        ctx = b.new_context(user_agent=ua) if ua else b.new_context()
        ctx.route(IDX, idx_handler)
        pg = ctx.new_page(); errs = []
        pg.on("pageerror", lambda e: errs.append(str(e)))
        if dark: pg.emulate_media(color_scheme="dark")
        if adena: pg.add_init_script(MOCK % (chain, reject))
        pg.goto(url); pg.wait_for_timeout(500)
        return pg, errs
    def txs(pg): return [c[1] for c in pg.evaluate("window.__calls") if c[0] == "DoContract"]

    # 1. One-approval setup from the real link card.
    pg, errs = page(local(links[0]))
    check("setup: title", pg.text_content("#actionTitle") == "Link this chat and set up alerts")
    n = pg.locator("#checks .check").count()
    check("setup: 4 watches + 1 allow listed", n == 5, n)
    check("setup: names shown", "Crier inbox" in pg.text_content("#checks") and "Tengen challenges" in pg.text_content("#checks") and "Quest demo notices" in pg.text_content("#checks"))
    check("setup: button counts calls", pg.text_content("#signBtn") == "Link and set up · 6 calls", pg.text_content("#signBtn"))
    pg.click("#x_2")  # untick Hearth
    check("setup: unticking updates count", pg.text_content("#signBtn") == "Link and set up · 5 calls", pg.text_content("#signBtn"))
    pg.screenshot(path="/tmp/pwtest/setup.png", full_page=True)
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.ok")
    t = txs(pg)
    check("setup: exactly one approval", len(t) == 1, len(t))
    msgs = t[0]["messages"]
    funcs = [m["value"]["func"] for m in msgs]
    check("setup: calls in order", funcs == ["LinkChannel", "AddWatch", "AddWatch", "AddWatch", "Allow"], funcs)
    check("setup: Hearth skipped", all("hearth" not in json.dumps(m) for m in msgs))
    import hashlib
    code = urlparse(links[0]).fragment.split("code=")[1]
    want = hashlib.sha256((code + ":g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04").encode()).hexdigest()
    check("setup: link hash is bound to the signer", msgs[0]["value"]["args"] == [want], msgs[0]["value"]["args"])
    check("setup: secret code never signed or shown", code not in json.dumps(t) and code not in pg.text_content("body"), "leak")
    check("setup: code is not in the query string", code not in urlparse(links[0]).query)
    check("setup: tengen args", msgs[1]["value"]["args"] == ["gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3", "ChallengeCreated", "opponent"], msgs[1]["value"]["args"])
    check("setup: all calls hit bell/v4 as the caller", all(m["value"]["pkg_path"].endswith("/bell/v4") and m["value"]["caller"].startswith("g1qzj") and m["type"] == "/vm.m_call" for m in msgs))
    check("setup: gas scales", t[0]["gasWanted"] == 50000000 and t[0]["gasFee"] == 100000, (t[0]["gasWanted"], t[0]["gasFee"]))
    check("setup: no page errors", not errs, errs)

    # 2. Watch suggestion opens pre-filled.
    pg, errs = page(local(links[1]))
    check("watch: prefilled", pg.input_value("#f_event") == "ChallengeCreated" and pg.input_value("#f_attr") == "opponent")
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.ok")
    t = txs(pg); check("watch: one AddWatch", len(t) == 1 and t[0]["messages"][0]["value"]["func"] == "AddWatch" and t[0]["gasWanted"] == 10000000)

    # 3. Mark all read in one approval.
    pg, errs = page(local(links[2]))
    check("ack: ids read into field", pg.input_value("#f_id") == "4,5", pg.input_value("#f_id"))
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.ok")
    m = txs(pg)[0]["messages"]
    check("ack: two Ack calls, one approval", [x["value"]["args"] for x in m] == [["4"], ["5"]], m)

    # 4. Validation.
    for url, label in [(PAGE + "?action=ack&ids=1,,2", "ack: bad list"), (PAGE + "?action=ack&ids=1,2,3,4,5,6,7", "ack: over six"),
                       (PAGE + "?action=link#code=XYZ", "link: bad code"), (PAGE + "?action=watch&pkg=gno.land/x/demo/grc20&event=Transfer", "watch: non-gno path refused"),
                       (PAGE + "?action=allow&realm=gno.land/r/../x", "allow: traversal refused")]:
        pg, _ = page(url)
        pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.bad")
        check(label, len(txs(pg)) == 0, pg.text_content("#actionMsg"))

    # 4b. bell/v2 watches shared packages: "any token sent to you".
    pg, _ = page(PAGE + "?action=watch&pkg=gno.land/p/nt/grc20/v0&event=Transfer&attr=to")
    pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
    m = txs(pg)[0]["messages"]
    check("watch: payment watch on a package", m[0]["value"]["func"] == "AddWatch" and m[0]["value"]["args"] == ["gno.land/p/nt/grc20/v0", "Transfer", "to"], m)

    # 4b2. Trying it with a friend: post a quest (also allows questdemo) and claim one.
    pg, errs = page(PAGE + "?action=quest&title=" + "Review%20my%20  realm")
    pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
    m = txs(pg)[0]["messages"]
    Q = REALM_PATH.replace("/bell/v4", "/questdemo/v4")
    check("quest: allow then post, one approval", [x["value"]["func"] for x in m] == ["Allow", "PostQuest"], m)
    check("quest: allow names questdemo on bell", m[0]["value"]["pkg_path"] == REALM_PATH and m[0]["value"]["args"] == [Q], m[0])
    check("quest: post goes to questdemo, spaces kept", m[1]["value"]["pkg_path"] == Q and m[1]["value"]["args"] == ["Review my realm"], m[1])
    pg, _ = page(PAGE + "?action=claim&id=3")
    pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
    m = txs(pg)[0]["messages"]
    check("claim: one Claim on questdemo", len(m) == 1 and m[0]["value"]["func"] == "Claim" and m[0]["value"]["pkg_path"] == Q and m[0]["value"]["args"] == ["3"], m)
    pg, _ = page(PAGE + "?action=claim&id=abc")
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.bad")
    check("claim: bad number refused", len(txs(pg)) == 0, pg.text_content("#actionMsg"))

    # 4b3. Following one thing: a watch can match a fixed value, written
    # out when it fits and as a SHA-256 prefix when it doesn't.
    import hashlib, urllib.parse as up
    D100 = "gno.land/r/nym-finney001/day100"; KINI = "gno.land/r/nym-kiniapp001/kini/v0"
    def add_watch(q):
        pg, errs = page(PAGE + "?action=watch&" + q)
        pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
        return txs(pg)[0]["messages"][0]["value"]["args"], errs
    args, errs = add_watch(up.urlencode({"pkg": D100, "event": "Claim", "attr": "founding", "value": "true"}))
    check("fixed: short value written out", args == [D100, "Claim", "founding:true"], args)
    tavern = "gno.land/r/nym-finney001/tavern"
    args, _ = add_watch(up.urlencode({"pkg": D100, "event": "Claim", "attr": "favorite", "value": tavern}))
    check("fixed: realm path hashed like the relay", args[2] == "favorite:" + hashlib.sha256(tavern.encode()).hexdigest()[:32], args)
    fact = "gno.land/r/nym-kiniapp001/pools/v0:gns-per-gnot"
    pre = "fact:" + hashlib.sha256(fact.encode()).hexdigest()[:32]
    args, _ = add_watch(up.urlencode({"pkg": KINI, "event": "FactChanged", "attr": pre}))
    check("fixed: an app's prebuilt attr=key:hash is kept", args == [KINI, "FactChanged", pre], args)
    args, errs = add_watch(up.urlencode({"pkg": D100, "event": "Claim", "attr": "address"}))
    check("fixed: no value still means your address", args[2] == "address" and not errs, (args, errs))
    long = "é" * 70 + "x"
    check("fixed: sha256 matches on long unicode input", pg.evaluate("s => sha256hex(s)", long) == hashlib.sha256(long.encode()).hexdigest())

    # 4b4. Poke: an app with no Bellcote code, only an event.
    POKE = REALM_PATH.replace("/bell/v4", "/poke/v1")
    pg, errs = page(PAGE + "?action=poke&to=" + ME + "&msg=gm%20%20friend")
    pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
    m = txs(pg)[0]["messages"]
    check("poke: calls Poke on poke/v1", len(m) == 1 and m[0]["value"]["pkg_path"] == POKE and m[0]["value"]["func"] == "Poke" and m[0]["value"]["args"] == [ME, "gm friend"], m)
    pg, _ = page(PAGE + "?action=pokes")
    pg.click("#signBtn"); pg.wait_for_function("window.__calls.some(c => c[0] === 'DoContract')")
    m = txs(pg)[0]["messages"]
    check("pokes: watches Poked where to is you", m[0]["value"]["func"] == "AddWatch" and m[0]["value"]["args"] == [POKE, "Poked", "to"], m)

    # 4c. Short preset keys from the bot expand to the same watches.
    pg, _ = page(PAGE + "?action=setup&p=tengen,pay,nonsense#code=" + "a" * 32)
    labels = pg.evaluate("[...document.querySelectorAll('#checks b')].map(b=>b.textContent)")
    check("setup: preset keys expand", labels == ["Tengen challenges", "Payments"], labels)

    # 5. Malformed and hostile setup items are dropped or shown as text.
    evil = PAGE + "?action=setup&w=gno.land/x/x|Transfer|to|Bad&w=javascript:alert(1)|E|a|X&w=gno.land/r/x/y|Ev ent|a|Y&w=gno.land/r/ok/z|Ok|to|<img src=x onerror=window.__pwned=1>&a=notarealm|Z#code=" + "ab"*16
    pg, errs = page(evil)
    check("setup: only the valid item survives", pg.locator("#checks .check").count() == 1, pg.locator("#checks .check").count())
    check("setup: names rendered as text", pg.locator("#checks img").count() == 0 and not pg.evaluate("window.__pwned") and "<img" in pg.text_content("#checks"))
    many = PAGE + "?action=setup" + "".join("&w=gno.land/r/x/a%d|E|to|N%d" % (i, i) for i in range(9)) + "#code=" + "ab"*16
    pg, _ = page(many)
    check("setup: capped at six calls", pg.locator("#checks .check").count() == 5)

    # 6. Wallet on the wrong network is switched.
    pg, _ = page(local(links[1]), chain="'gnoland1'")
    pg.wait_for_function("document.getElementById('walletTitle').textContent === 'Connected'")
    check("network: switched to onyx-1", ["SwitchNetwork", "onyx-1"] in pg.evaluate("window.__calls"))

    # 7. Rejection keeps the page usable.
    pg, _ = page(local(links[1]), reject="true")
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.bad")
    check("reject: message shown", "rejected" in pg.text_content("#actionMsg"))
    check("reject: can retry", pg.is_enabled("#signBtn") and pg.text_content("#signBtn") == "Add watch", pg.text_content("#signBtn"))

    # 8. Phones.
    pg, errs = page(local(links[0]), ua=PHONE, adena=False)
    check("phone: guidance shown", pg.is_visible("#phoneCard"))
    check("phone: connect offers the app", pg.text_content("#connectBtn") == "Open in Adena app", pg.text_content("#connectBtn"))
    check("phone: setup still listed", pg.locator("#checks .check").count() == 5)
    pg.set_viewport_size({"width": 390, "height": 844})
    pg.screenshot(path="/tmp/pwtest/phone.png", full_page=True)
    check("phone: nothing wider than the screen", pg.evaluate("document.documentElement.scrollWidth") <= 390, pg.evaluate("document.documentElement.scrollWidth"))
    pg, _ = page(local(links[0]), ua=PHONE, adena=True)
    check("phone with a wallet: no guidance", not pg.is_visible("#phoneCard"))
    pg, _ = page(local(links[0]), adena=False)
    check("desktop without Adena: no phone card", not pg.is_visible("#phoneCard"))

    # 9. Dark mode renders.
    pg, errs = page(local(links[2]), dark=True)
    pg.screenshot(path="/tmp/pwtest/dark.png", full_page=True)
    check("dark: no errors", not errs, errs)

    # 11. Event picker and "apps that mention you".
    pg, errs = page(PAGE + "?action=watch")
    pg.wait_for_selector("#mentions .chip")
    mtext = pg.text_content("#mentions")
    check("mentions: tengen listed with field", "tengen/v3 · ChallengeCreated" in mtext and "when opponent is you" in mtext and "seen 3×" in mtext, mtext)
    check("mentions: Bellcote's own realm left out", "bell/v4" not in mtext)
    check("mentions: malformed field dropped", "x y" not in mtext)
    pg.click("#mentions .chip >> nth=0")
    check("mentions: pick fills all three", pg.input_value("#f_pkg") == TENGEN and pg.input_value("#f_event") == "ChallengeCreated" and pg.input_value("#f_attr") == "opponent")
    pg.fill("#f_pkg", HEARTH); pg.wait_for_function("document.getElementById('picker').textContent.includes('hearth/perp emits') && !document.getElementById('picker').textContent.includes('Looking up')")
    ptext = pg.text_content("#picker")
    check("picker: events with address fields", "PositionClosed" in ptext and "when trader is you · 3 recent" in ptext, ptext)
    check("picker: events without one offered as every time", "Fundingevery time" in ptext.replace(" ", "") or "every time · 1 recent" in ptext, ptext)
    check("picker: hostile and foreign events dropped", "<script>" not in ptext and "script" not in ptext and "Elsewhere" not in ptext and pg.locator("#picker script").count() == 0, ptext)
    pg.click("#picker .chip >> nth=0")
    check("picker: pick fills event and field", pg.input_value("#f_event") == "PositionClosed" and pg.input_value("#f_attr") == "trader")
    pg.click("#signBtn"); pg.wait_for_selector("#actionMsg.ok")
    check("picker: signs the picked watch", txs(pg)[-1]["messages"][0]["value"]["args"] == [HEARTH, "PositionClosed", "trader"], txs(pg)[-1]["messages"][0]["value"]["args"])
    check("picker: no page errors", not errs, errs)
    pg.screenshot(path="/tmp/pwtest/picker.png", full_page=True)

    ctx = b.new_context(); ctx.route(IDX, lambda r: r.abort())
    pg = ctx.new_page(); pg.add_init_script(MOCK % ("'onyx-1'", "false"))
    pg.goto(PAGE + "?action=watch&pkg=" + HEARTH); pg.wait_for_timeout(1500)
    check("picker: indexer down is explained", "Couldn't reach the indexer" in pg.text_content("#picker"), pg.text_content("#picker"))
    check("mentions: hidden when indexer is down", not pg.is_visible("#mentions"))
    ctx.close()

    # 10. Adena Mobile deep links, round trip.
    import base64
    def dec(s):
        s += "=" * (-len(s) % 4); return json.loads(base64.urlsafe_b64decode(s))
    def enc(o): return base64.urlsafe_b64encode(json.dumps(o).encode()).decode().rstrip("=")
    ctx = b.new_context(user_agent=PHONE, viewport={"width": 390, "height": 844})
    ctx.route(IDX, idx_handler)
    pg = ctx.new_page(); errs = []
    pg.on("pageerror", lambda e: errs.append(str(e)))
    setup_url = local(links[0])
    pg.goto(setup_url); pg.wait_for_timeout(300)
    hook = "window.__opened = []; Bellcote.open = u => window.__opened.push(u); 0"
    pg.evaluate(hook)
    pg.click("#connectBtn")
    opened = pg.evaluate("window.__opened")
    check("app: connect opens adena://request", len(opened) == 1 and opened[0].startswith("adena://request?payload="), opened)
    req = dec(opened[0].split("payload=")[1])
    check("app: connect payload", req["version"] == 1 and req["method"] == "connect" and req["chainId"] == "onyx-1" and req["callback"] == PAGE and req["dapp"]["name"] == "Bellcote" and req["dapp"]["icon"].endswith("/icon.svg"), req)
    pg.wait_for_timeout(2700)
    check("app: missing app is explained", "didn't open" in pg.text_content("#walletMsg"), pg.text_content("#walletMsg"))

    addr = "g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04"
    pg.goto(PAGE + "?response=" + enc({"version": 1, "requestId": req["id"], "result": {"address": addr, "chainId": "onyx-1", "publicKey": "x"}}))
    pg.wait_for_timeout(400)
    check("app: back on the original page", "action=setup" in pg.url and "response=" not in pg.url and "#code=" in pg.url, pg.url)
    check("app: shows connected", pg.text_content("#walletTitle") == "Connected to the Adena app" and pg.text_content("#walletAddr") == addr)
    check("app: phone card hidden", not pg.is_visible("#phoneCard"))
    check("app: ready to sign all six", pg.text_content("#signBtn") == "Link and set up · 6 calls", pg.text_content("#signBtn"))

    pg.evaluate(hook)
    pg.click("#signBtn")
    opened = pg.evaluate("window.__opened")
    sreq = dec(opened[0].split("payload=")[1])
    p2 = sreq["params"]
    check("app: sign-and-broadcast payload", sreq["method"] == "sign-and-broadcast" and sreq["chainId"] == "onyx-1" and sreq["expiresAt"] > 0, sreq["method"])
    code_m = urlparse(links[0]).fragment.split("code=")[1]
    check("app: link hash bound to the app's account", p2["messages"][0]["value"]["args"] == [hashlib.sha256((code_m + ":" + addr).encode()).hexdigest()], p2["messages"][0]["value"]["args"])
    check("app: six calls signed by the account", len(p2["messages"]) == 6 and all(m["value"]["caller"] == addr and m["type"] == "/vm.m_call" for m in p2["messages"]))
    check("app: fee and gas as strings", p2["gasFee"] == "120000ugnot" and p2["gasWanted"] == "60000000", (p2["gasFee"], p2["gasWanted"]))
    check("app: payload under 64 KiB", len(opened[0]) < 64 * 1024)

    pg.goto(PAGE + "?response=" + enc({"version": 1, "requestId": sreq["id"], "result": {"hash": "h", "height": 1741300}}))
    pg.wait_for_timeout(400)
    check("app: success shown", "All set" in pg.text_content("#actionMsg") and "1,741,300" in pg.text_content("#actionMsg"), pg.text_content("#actionMsg"))

    pg.evaluate(hook); pg.click("#signBtn")
    r3 = dec(pg.evaluate("window.__opened")[0].split("payload=")[1])
    pg.goto(PAGE + "?response=" + enc({"version": 1, "requestId": r3["id"], "error": {"code": "USER_REJECTED", "message": "rejected"}}))
    pg.wait_for_timeout(400)
    check("app: decline explained", pg.text_content("#walletMsg") == "You declined in Adena.", pg.text_content("#walletMsg"))
    check("app: still connected after a decline", pg.text_content("#walletTitle") == "Connected to the Adena app")

    pg.goto(PAGE + "?response=" + enc({"version": 1, "requestId": "someone-else", "result": {"hash": "x"}}))
    pg.wait_for_timeout(300)
    check("app: stray reply rejected", "doesn't match" in pg.text_content("#walletMsg"), pg.text_content("#walletMsg"))
    pg.goto(PAGE + "?response=%%%garbage")
    pg.wait_for_timeout(300)
    check("app: garbage reply handled", "couldn't read" in pg.text_content("#walletMsg"), pg.text_content("#walletMsg"))
    check("app: no page errors", not errs, errs)
    ctx.close()

    # A link from the mainnet relay carries ?net=gnoland-1: the page signs on mainnet.
    ctx = b.new_context(); pg = ctx.new_page()
    pg.route(re.compile(r"^https://fonts\..*"), lambda r: r.abort())
    pg.goto(PAGE + "?net=gnoland-1&action=ack&id=1"); pg.wait_for_timeout(500)
    check("mainnet: page names the chain", pg.text_content("#chainPill") == "gnoland-1" and pg.text_content("#chainName") == "Gno.land", pg.text_content("#chainPill"))
    check("mainnet: mobile wallet returns to mainnet", pg.evaluate("SELF").endswith("/sign/index.html?net=gnoland-1"), pg.evaluate("SELF"))
    ctx.close()

    # Adena locked: its unlock screen can swallow the answers to both the
    # connect and the sign request. The page must notice on its own.
    HANG = MOCK % ("'onyx-1'", "false") + """
window.__t0 = Date.now();
window.adena.AddEstablish = (n, c) => { __calls.push(['AddEstablish', c]); return new Promise(() => {}); };
const realGet = window.adena.GetAccount;
window.adena.GetAccount = async () => Date.now() - window.__t0 < 2500 ? {status:'failure', type:'NOT_CONNECTED'} : realGet();
window.adena.DoContract = (tx) => { __calls.push(['DoContract', tx]); return new Promise(() => {}); };
"""
    ctx = b.new_context()
    landed = {"yes": False}
    def idx_or_call(route):
        q = json.loads(route.request.post_data)["query"]
        if "MsgCall" in q:
            assert "1791700" in q and ME in q, q
            txs = [{"block_height": 1791720, "success": True}] if landed["yes"] else []
            return route.fulfill(status=200, headers={"access-control-allow-origin": "*", "content-type": "application/json"}, body=json.dumps({"data": {"getTransactions": txs}}))
        return idx_handler(route)
    ctx.route(IDX, idx_or_call)
    ctx.route(re.compile(r"^https://rpc\.onyx\.testnets\.gno\.land(:443)?/status"), lambda r: r.fulfill(status=200, headers={"access-control-allow-origin": "*", "content-type": "application/json"}, body=json.dumps({"result": {"sync_info": {"latest_block_height": "1791700"}}})))
    pg = ctx.new_page(); errs = []
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.add_init_script(HANG)
    pg.goto(local(links[0]))
    pg.wait_for_function("document.getElementById('walletTitle').textContent === 'Connected'", timeout=10000)
    check("locked: connects without a refresh", pg.text_content("#walletAddr") == ME, pg.text_content("#walletAddr"))
    pg.click("#signBtn")
    pg.wait_for_timeout(4000)
    check("locked: still waiting while nothing has landed", pg.text_content("#signBtn") == "Waiting for Adena…", pg.text_content("#signBtn"))
    landed["yes"] = True
    pg.wait_for_selector("#actionMsg.ok", timeout=10000)
    check("locked: notices the landed transaction", "1,791,720" in pg.text_content("#actionMsg") and pg.text_content("#signBtn") == "Done", pg.text_content("#actionMsg"))
    check("locked: no page errors", not errs, errs)
    ctx.close()
    b.close()
fails = [r for r in results if not r[1]]
print(f"\n{len(results)-len(fails)}/{len(results)} passed")
sys.exit(1 if fails else 0)
