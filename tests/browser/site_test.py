import json, base64, re, sys
from playwright.sync_api import sync_playwright
BASE="http://localhost:8766/"
R2="gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"
ME="g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04"
notices=[{"id":i,"from":"gno.land/r/acme/quests","kind":"claim","title":f"Your quest #{i} was claimed","link":"/r/acme/quests:%d"%i,"height":1741000+i,"read":i<3} for i in range(1,8)]
notices.append({"id":9,"from":"gno.land/r/x/y","kind":"","title":"<script>alert(1)</script> \"quoted\"","link":"","height":1741100,"read":False})
acct={"unread":6,"linked":False,"allowed":["gno.land/r/acme/quests"],"watches":[{"id":2,"pkg_path":"gno.land/p/nt/grc20/v0","event_type":"Transfer","attr_key":"to"}]}
state={"fail":False}
def gostr(o):
    s=json.dumps(o); return '("'+s.replace('\\','\\\\').replace('"','\\"')+'" string)'
def rpc(route):
    req=route.request
    if req.method=="GET" and "/status" in req.url:
        return route.fulfill(headers={"access-control-allow-origin":"*"},json={"result":{"sync_info":{"latest_block_height":"1745212"}}})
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
    m=re.search(r'pkg_path: \{eq: \\?"([^"\\]+)\\?"\}, type: \{eq: \\?"(\w+)',q)
    if m:
        pkg,typ=m.group(1),m.group(2)
        key={"ChallengeCreated":"opponent","Transfer":"to","Drawn":"winner","Noticed":"to","PositionClosed":"trader"}.get(typ,"to")
        attrs=[{"key":key,"value":"g1someoneelse0000000000000000000000000000"},{"key":"gameID","value":"7"}]
        if typ=="Transfer": attrs.append({"key":"token","value":"gno.land/r/g1x/hearth/husd.HUSD.0"})
        txs=[{"hash":base64.b64encode(bytes([9])*32).decode(),"block_height":1745000+len(pkg)%50,"response":{"events":[{"type":typ,"pkg_path":pkg,"attrs":attrs}]}}]
        return route.fulfill(headers={"access-control-allow-origin":"*"},json={"data":{"getTransactions":txs}})
    if "attrs: {value" in q:
        who=re.search(r'eq: \\?"(g1[0-9a-z]{38})',q).group(1)
        evs=[{"type":"ChallengeCreated","pkg_path":"gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3","attrs":[{"key":"gameID","value":"23"},{"key":"opponent","value":who}]},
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
        # mainnet is the default now; these checks use Onyx data
        pg.route("**/config.js", lambda r: r.fulfill(body=open("docs/config.js").read().replace('const live = "gnoland-1"', 'const live = "onyx-1"'), content_type="text/javascript"))
        pg.route(re.compile(r"^https://rpc\.onyx\.testnets\.gno\.land(:443)?/.*"), rpc)
        pg.route("https://indexer.onyx.testnets.gno.land/**", idx)
        pg.route(re.compile(r"^https://fonts\..*"), lambda r: r.abort())
        pg.goto(BASE); pg.wait_for_timeout(2500)
        check(label+" stats", "1,234" in pg.inner_text("#stats"))
        check(label+" feed", "Notice from acme/quests" in pg.inner_text("#feed"))
        check(label+" feed escaped", "<b>" not in pg.inner_html("#feed"))
        check(label+" live", "updated" in pg.inner_text("#liveState"))
        check(label+" telegram button", pg.get_attribute(".hero .btn.light","href")=="https://t.me/BellcoteBot")
        check(label+" discord add link", pg.evaluate("[...document.querySelectorAll('a')].some(a=>a.href.includes('client_id=1580268547677102112')&&a.href.includes('applications.commands'))"))
        check(label+" no sideways scroll on home", pg.evaluate("document.documentElement.scrollWidth")<=vp["width"])
        check(label+" header shows the Bellcote mark", pg.evaluate("document.querySelectorAll('.brand svg circle').length")==4)
        check(label+" favicon and touch icon are served", pg.evaluate("""Promise.all(['brand/favicon.svg','brand/favicon-32.png','brand/apple-touch-icon.png'].map(u=>fetch(u).then(r=>r.ok))).then(a=>a.every(Boolean))"""))
        check(label+" block counter", pg.inner_text("#blockNow")=="1,745,212" or label=="phone")
        st=pg.inner_text("#tilt")
        check(label+" stage shows real events", "Challenge created" in st and "HUSD received" in st and "sample" not in st)
        check(label+" apps grid has catalog", pg.evaluate("document.querySelectorAll('#appGrid .app').length")==6)
        check(label+" apps show when they last fired", "last " in pg.inner_text("#appGrid"))
        check(label+" app card opens a prefilled watch", "action=watch&pkg=gno.land%2Fr%2Fg16v9" in pg.get_attribute("#appGrid [data-app='0']","href"))
        check(label+" queue hidden when empty", not pg.is_visible("#queue"))
        pg.fill("#scanAddr", ME); pg.click("#scanForm button"); pg.wait_for_timeout(1200)
        check(label+" scan marks apps that named you", pg.evaluate("document.querySelectorAll('#appGrid .app.named').length")==2 and "2 apps already know" in pg.inner_text("#scanNote"))
        check(label+" scan offers ring", "Ring me next time" in pg.inner_text("#missCta"))
        check(label+" own realm never listed", "bell/v" not in pg.inner_text("#appGrid"))
        pg.screenshot(path=f"/tmp/sitetest/{label}_home.png", full_page=True)
        pg.goto(BASE+"#/apps"); pg.wait_for_timeout(600)
        check(label+" apps link scrolls to the grid", pg.evaluate("window.scrollY")>300 and (label=="phone" or pg.get_attribute("nav.links a[data-r='apps']","aria-current")=="page"))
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
            check(label+" no sideways scroll on inbox", pg.evaluate("document.documentElement.scrollWidth")<=390)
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
    # Mainnet: ?net=gnoland-1 reads gno.land, links carry the chain, and apps
    # that aren't deployed there yet show as coming.
    on_main={"gno.land/p/nt/grc20/v0", R2}
    def main_rpc(route):
        req=route.request
        if req.method=="POST":
            body=json.loads(req.post_data)
            if body["params"]["path"]=="vm/qfile":
                path=base64.b64decode(body["params"]["data"]).decode()
                if path not in on_main:
                    return route.fulfill(headers={"access-control-allow-origin":"*"},json={"result":{"response":{"ResponseBase":{"Error":{"@type":"/vm.InvalidPkgPathError"},"Data":None}}}})
        return rpc(route)
    pg=b.new_page(viewport={"width":1440,"height":900}); errs=[]
    pg.on("pageerror", lambda e: errs.append(str(e)))
    seen=[]
    pg.on("request", lambda r: seen.append(r.url))
    pg.route(re.compile(r"^https://rpc\.gno\.land(:443)?/.*"), main_rpc)
    pg.route("https://indexer.gno.land/**", idx)
    pg.route(re.compile(r"^https://rpc\.onyx.*|^https://indexer\.onyx.*"), lambda r: r.abort())
    pg.route(re.compile(r"^https://fonts\..*"), lambda r: r.abort())
    pg.goto(BASE+"?net=gnoland-1"); pg.wait_for_timeout(2500)
    check("mainnet: shows gnoland-1", pg.inner_text("#chainId")=="gnoland-1")
    check("mainnet: never calls Onyx", not any("onyx" in u for u in seen))
    tengen=pg.locator('#appGrid .app', has_text="Tengen")
    pay=pg.locator('#appGrid .app', has_text="Payments")
    check("mainnet: undeployed app shows as coming", tengen.count()==1 and "Not on Gno.land yet" in tengen.inner_text() and tengen.get_attribute("href") is None)
    check("mainnet: deployed app links to signing with the chain", pay.count()==1 and (pay.get_attribute("href") or "").startswith(("sign/?net=gnoland-1&action=watch", "sign/?action=watch")))  # no net= when mainnet is the default
    check("mainnet: cost line names mainnet", "Gno.land mainnet" in pg.text_content("body"))
    check("mainnet: no js errors", not errs) or print(errs)
    b.close()
print(f"{ok} passed, {fail} failed")
