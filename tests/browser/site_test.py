import json, base64, re, sys
from playwright.sync_api import sync_playwright
BASE="http://localhost:8766/"
R2="gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v2"
ME="g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04"
notices=[{"id":i,"from":"gno.land/r/acme/quests","kind":"claim","title":f"Your quest #{i} was claimed","link":"/r/acme/quests:%d"%i,"height":1741000+i,"read":i<3} for i in range(1,8)]
notices.append({"id":9,"from":"gno.land/r/x/y","kind":"","title":"<script>alert(1)</script> \"quoted\"","link":"","height":1741100,"read":False})
acct={"unread":6,"linked":False,"allowed":["gno.land/r/acme/quests"],"watches":[{"id":2,"pkg_path":"gno.land/p/nt/grc20/v0","event_type":"Transfer","attr_key":"to"}]}
state={"fail":False}
def gostr(o):
    s=json.dumps(o); return '("'+s.replace('\\','\\\\').replace('"','\\"')+'" string)'
def rpc(route):
    req=route.request
    if req.method=="GET":
        return route.fulfill(headers={"access-control-allow-origin":"*"},json={"result":{"block":{"header":{"time":"2026-12-09T21:00:00Z"}}}})
    if state["fail"]: return route.fulfill(status=502, body="x", headers={"access-control-allow-origin":"*"})
    body=json.loads(req.post_data); expr=base64.b64decode(body["params"]["data"]).decode()
    expr=re.sub(r"^.*/bell/v[0-9]\.","",expr)
    if expr.startswith("InboxJSON"): out=gostr(notices)
    elif expr.startswith("AccountJSON"): out=gostr(acct)
    elif expr.startswith("StatsJSON"): out=gostr({"posted":1234,"read":800,"dismissed":3,"watches":11,"sending_realms":4,"users":38})
    elif expr.startswith("SenderJSON"): out=gostr({"realm":"x","sent":10,"read":7,"allowed_by":5,"refused":{"not_allowed":1,"rate_limited":0,"inbox_full":2}})
    elif expr.startswith("UnreadCount"): out="(6 int)"
    elif expr.startswith("Stats"): out="(5 uint64)\n(3 uint64)\n(2 int)\n(1 int)"
    else: out="(0 int)"
    route.fulfill(headers={"access-control-allow-origin":"*"},json={"result":{"response":{"ResponseBase":{"Error":None,"Data":base64.b64encode(out.encode()).decode()}}}})
def idx(route):
    q=json.loads(route.request.post_data)["query"]
    if "attrs: {value" in q:
        who=re.search(r'eq: \\?"(g1[0-9a-z]{38})',q).group(1)
        evs=[{"type":"ChallengeCreated","pkg_path":"gno.land/r/g16v9/tengen/v3","attrs":[{"key":"gameID","value":"23"},{"key":"opponent","value":who}]},
             {"type":"Transfer","pkg_path":"gno.land/p/nt/grc20/v0","attrs":[{"key":"token","value":"gno.land/r/g1x/hearth/husd.HUSD.0"},{"key":"to","value":who},{"key":"value","value":"5"}]},
             {"type":"WatchAdded","pkg_path":R2,"attrs":[{"key":"owner","value":who}]}]
        txs=[{"hash":base64.b64encode(bytes([i])*32).decode(),"block_height":1741000+i,"response":{"events":[e]}} for i,e in enumerate(evs)]
        return route.fulfill(headers={"access-control-allow-origin":"*"},json={"data":{"getTransactions":txs}})
    tx={"hash":base64.b64encode(b"\x01"*32).decode(),"block_height":1741551,"response":{"events":[{"type":"Notice","pkg_path":R2,"attrs":[{"key":"to","value":ME},{"key":"from","value":"gno.land/r/acme/quests"},{"key":"title","value":"Hi <b>x</b>"}]}]}}
    route.fulfill(headers={"access-control-allow-origin":"*"},json={"data":{"getTransactions":[tx]}})
ok=fail=0
def check(name, cond):
    global ok,fail
    if cond: ok+=1
    else: fail+=1; print("FAIL:",name)
with sync_playwright() as p:
    b=p.chromium.launch()
    for vp,label in [({"width":1440,"height":1000},"desk"),({"width":390,"height":844},"phone")]:
        pg=b.new_page(viewport=vp); errs=[]
        pg.on("pageerror", lambda e: errs.append(str(e)))
        pg.route("**/config.js", lambda r: r.fulfill(body=open("docs/config.js").read(), content_type="text/javascript"))
        pg.route(re.compile(r"^https://rpc\.onyx\.testnets\.gno\.land(:443)?/.*"), rpc)
        pg.route("https://indexer.onyx.testnets.gno.land/**", idx)
        pg.route(re.compile(r"^https://fonts\..*"), lambda r: r.abort())
        pg.goto(BASE); pg.wait_for_timeout(2500)
        check(label+" stats", "1,234" in pg.inner_text("#stats"))
        check(label+" feed", "Notice from acme/quests" in pg.inner_text("#feed"))
        check(label+" feed escaped", "<b>" not in pg.inner_html("#feed"))
        check(label+" live", "updated" in pg.inner_text("#liveState"))
        check(label+" telegram button", pg.get_attribute(".hero .btn.pri","href")=="https://t.me/BellcoteBot")
        check(label+" discord add link", pg.evaluate("[...document.querySelectorAll('a')].some(a=>a.href.includes('client_id=1580268547677102112')&&a.href.includes('applications.commands'))"))
        t=pg.inner_text("#missed")
        check(label+" scan: tengen in words", "challenged you to a game of Go" in t)
        check(label+" scan: payment names token", "HUSD arrived in your wallet" in t and "hearth/husd" in t)
        check(label+" scan: own realm left out", "bell" not in t.lower())
        check(label+" scan: sample marked", "sample address" in pg.inner_text("#scanNote"))
        check(label+" scan: count", pg.inner_text("#missCount")=="2")
        check(label+" scan: initials from app name", pg.evaluate("[...document.querySelectorAll('.mono-tile')].map(t=>t.textContent).join(',')")=="TE,HU")
        check(label+" queue hidden when empty", not pg.is_visible("#queue"))
        check(label+" scan: cta shown", pg.is_visible("#missCta"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_home.png", full_page=True)
        pg.goto(BASE+"#/inbox"); pg.wait_for_timeout(400)
        check(label+" connect state", "Connect to open your inbox" in pg.inner_text("#view"))
        pg.fill("#addr","nope"); pg.click("#byAddr button"); pg.wait_for_timeout(200)
        check(label+" bad addr toast", "isn't a g1" in pg.inner_text("#toast"))
        pg.evaluate(f"localStorage.setItem('bellcote.address','{ME}')")
        pg.reload(); pg.wait_for_timeout(1800)
        t=pg.inner_text("#view")
        check(label+" heading counts what needs you", "5 need you" in pg.inner_text("#ih"))
        check(label+" groups", "Needs you" in t and "Updates" in t)
        check(label+" not linked hint", "No chat is linked" in t)
        check(label+" xss escaped", pg.evaluate("document.querySelectorAll('#view script').length")==0 and "<script>alert(1)</script>" in t)
        check(label+" badge", pg.evaluate("[...document.querySelectorAll('[data-badge]')].some(b=>!b.hidden && b.textContent==='6')"))
        if label=="desk":
            check(label+" pane shows first unread", "Your quest #7 was claimed" in pg.inner_text("#pane") and "Why you got this" in pg.inner_text("#pane"))
            check(label+" pane history", "Earlier from acme/quests" in pg.inner_text("#pane"))
            pg.click("[data-pick='9']"); pg.click("[data-pick='7']")
            check(label+" queue shows", pg.is_visible("#queue") and "2 marked read" in pg.inner_text("#queueText"))
            check(label+" queue signs both at once", pg.get_attribute("#queueSign","href") in ("sign/?action=ack&ids=9%2C7",))
            pg.click("#queueClear"); pg.wait_for_timeout(400)
            check(label+" undo clears queue", not pg.evaluate("document.getElementById('queue').classList.contains('show')"))
            check(label+" undo unticks boxes", pg.evaluate("[...document.querySelectorAll('[data-pick]')].every(c=>!c.checked)"))
            pg.keyboard.press("j"); pg.keyboard.press("e"); pg.wait_for_timeout(200)
            check(label+" keyboard j then e queues", "1 marked read" in pg.inner_text("#queueText"))
            pg.click("#queueClear")
            pg.screenshot(path=f"/tmp/sitetest/{label}_inbox.png")
        else:
            check(label+" tab bar", pg.is_visible("nav.tabbar"))
            check(label+" connect reachable on phone", pg.is_visible("#connect"))
            check(label+" swipe explained", pg.is_visible(".swipe-hint"))
            check(label+" pane hidden on phone", not pg.is_visible("#pane"))
            pg.screenshot(path=f"/tmp/sitetest/{label}_inbox.png")
            pg.click(".row[data-id='7']"); pg.wait_for_timeout(300)
            check(label+" tap opens reading view", pg.is_visible("#pane") and pg.is_visible("#back"))
            pg.screenshot(path=f"/tmp/sitetest/{label}_reading.png")
            pg.click("#back"); pg.wait_for_timeout(200)
            check(label+" back returns to list", pg.is_visible("#list"))
        pg.click("[data-tab='apps']"); pg.wait_for_timeout(200)
        t=pg.inner_text("#list")
        check(label+" apps tab lists watches", "grc20/v0" in t and "when to is you" in t)
        check(label+" apps tab lists allowed", "acme/quests" in t)
        pg.click("[data-tab='notices']")
        state["fail"]=True; pg.goto(BASE+"#/inbox/"+ME.replace("q","p")); pg.reload(); pg.wait_for_timeout(1500)
        check(label+" offline state", "Can't read the chain" in pg.inner_text("#view"))
        state["fail"]=False
        pg.goto(BASE+"#/builders/gno.land%2Fr%2Facme%2Fquests"); pg.wait_for_timeout(1200)
        t=pg.inner_text("#view"); check(label+" sender stats", "70%" in t and "inbox full" in t)
        pg.fill("#cTitle","Round 4 is due"); pg.wait_for_timeout(100)
        check(label+" composer previews update", pg.inner_text("#pT1").endswith("Round 4 is due") and "Round 4 is due" in pg.inner_text("#code"))
        pg.fill("#cTo","nope"); pg.wait_for_timeout(100)
        check(label+" composer flags bad recipient", "✗ Recipient" in pg.inner_text("#cChecks"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_builders.png", full_page=True)
        pg.goto(BASE+"?action=ack&id=3"); pg.wait_for_timeout(800)
        check(label+" legacy redirect", "/sign/?action=ack&id=3" in pg.url)
        pg.goto(BASE+"#code=abc"); pg.wait_for_timeout(800)
        check(label+" fragment redirect", "/sign/#code=abc" in pg.url)
        check(label+" no js errors", not errs) or print(errs)
    b.close()
print(f"{ok} passed, {fail} failed")
