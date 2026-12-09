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
        pg.route("**/config.js", lambda r: r.fulfill(body=open("/home/claude/bellcote-repo/docs/config.js").read().replace("bell/v1","bell/v2"), content_type="text/javascript"))
        pg.route(re.compile(r"^https://rpc\.onyx\.testnets\.gno\.land(:443)?/.*"), rpc)
        pg.route(re.compile(r"^https://indexer.*"), idx) if False else pg.route("https://indexer.onyx.testnets.gno.land/**", idx)
        pg.route("https://fonts.**", lambda r: r.abort())
        pg.goto(BASE); pg.wait_for_timeout(1500)
        check(label+" stats", pg.inner_text("#stats").count("1,234")==1)
        check(label+" feed", "Notice from acme/quests" in pg.inner_text("#feed"))
        check(label+" feed escaped", "<b>" not in pg.inner_html("#feed") or "&lt;b&gt;" in pg.inner_html("#feed"))
        check(label+" live", "updated" in pg.inner_text("#liveState"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_tower.png", full_page=True)
        # inbox without address
        pg.goto(BASE+"#/inbox"); pg.wait_for_timeout(500)
        check(label+" connect state", "Connect to see your inbox" in pg.inner_text("#view"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_noaddr.png")
        pg.fill("#addr","nope"); pg.click("#byAddr button"); pg.wait_for_timeout(200)
        check(label+" bad addr toast", "isn't a g1" in pg.inner_text("#toast"))
        pg.evaluate(f"localStorage.setItem('bellcote.address','{ME}')")
        pg.goto(BASE+"#/inbox"); pg.reload(); pg.wait_for_timeout(1500)
        t=pg.inner_text("#view")
        check(label+" unread heading", "6 unread" in t)
        check(label+" not linked hint", "No chat is linked" in t)
        check(label+" xss escaped", pg.evaluate("document.querySelectorAll('#list script').length")==0 and "<script>alert(1)</script>" in t)
        check(label+" badge", pg.evaluate("[...document.querySelectorAll('[data-badge]')].some(b=>!b.hidden && b.textContent==='6')"))
        check(label+" watch shown", "grc20/v0" in t and "to is you" in t)
        pg.click("[data-id='9']"); pg.click("[data-id='7']")
        check(label+" bar", pg.is_visible("#bar"))
        href=pg.get_attribute("#barRead","href"); check(label+" bar ack href", href in ("sign/?action=ack&ids=9%2C7","sign/?action=ack&ids=9,7"))
        check(label+" dismiss href", "action=dismiss" in pg.get_attribute("#barDismiss","href"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_inbox.png", full_page=True)
        pg.click("[data-f='unread']"); pg.wait_for_timeout(200)
        check(label+" filter unread", pg.evaluate("document.querySelectorAll('.notice').length")==6)
        # offline
        state["fail"]=True; pg.goto(BASE+"#/inbox/"+ME.replace("q","p")); pg.reload(); pg.wait_for_timeout(1500)
        check(label+" offline state", "Can't read the chain" in pg.inner_text("#view"))
        state["fail"]=False
        pg.goto(BASE+"#/builders/"+ "gno.land%2Fr%2Facme%2Fquests"); pg.wait_for_timeout(1200)
        t=pg.inner_text("#view"); check(label+" sender stats", "70%" in t and "inbox full" in t)
        pg.screenshot(path=f"/tmp/sitetest/{label}_builders.png", full_page=True)
        # legacy redirect
        pg.goto(BASE+"?action=ack&id=3"); pg.wait_for_timeout(800)
        check(label+" legacy redirect", "/sign/?action=ack&id=3" in pg.url)
        pg.goto(BASE+"#code=abc"); pg.wait_for_timeout(800)
        check(label+" fragment redirect", "/sign/#code=abc" in pg.url)
        check(label+" no js errors", not errs) or print(errs)
    b.close()
print(f"{ok} passed, {fail} failed")
