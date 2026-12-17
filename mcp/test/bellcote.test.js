import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import * as bc from "../src/bellcote.js";

const fakeRPC = (out) => async () => ({ json: async () => ({ result: { response: { ResponseBase: { Data: Buffer.from(out).toString("base64") } } } }) });

test("watchFilter matches the signing page and the relay", () => {
  assert.equal(bc.watchFilter("", ""), "");
  assert.equal(bc.watchFilter("recipient"), "recipient");
  assert.equal(bc.watchFilter("founding", "true"), "founding:true");
  assert.equal(bc.watchFilter("campaignId", "4"), "campaignId:4");
  const fact = "gno.land/r/nym-kiniapp001/sandbox/v0:number";
  assert.equal(bc.watchFilter("fact", fact), "fact:" + createHash("sha256").update(fact).digest("hex").slice(0, 32));
  assert.equal(bc.watchFilter("fact", fact), "fact:6322988b9ea3f26905d15945737c8fb4"); // the live Kini watch
  assert.throws(() => bc.watchFilter("bad key", "x"));
});

test("links go to the signing page with the right action", () => {
  const w = bc.watchLink({ pkg: "gno.land/r/nym-coogift777/coo", event: "Claimed", attr: "campaignId", value: "4" });
  assert.match(w.link, /^https:\/\/bellcote\.vercel\.app\/sign\/\?action=watch&pkg=gno\.land%2Fr%2Fnym-coogift777%2Fcoo&event=Claimed&attr=campaignId&value=4$/);
  assert.equal(w.stores, "campaignId:4");
  assert.match(bc.allowLink({ realm: "gno.land/r/x/y", network: "testnet" }).link, /\?net=onyx-1&action=allow&realm=/);
  assert.match(bc.pokeLink({ to: "g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk", message: "gm" }).link, /action=poke&to=g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk&msg=gm$/);
});

test("bad input is refused before anything is read or linked", () => {
  assert.throws(() => bc.watchLink({ pkg: "gno.land/r/../x", event: "E" }));
  assert.throws(() => bc.watchLink({ pkg: "https://evil.example", event: "E" }));
  assert.throws(() => bc.pokeLink({ to: "nope" }));
  assert.throws(() => bc.pokeLink({ to: "g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk", message: "a\nb" }));
  assert.throws(() => bc.inbox('g1"); Evil("'));
  assert.throws(() => bc.network("devnet"));
});

test("reads parse the realm's JSON", async () => {
  const out = '("{\\"posted\\":1,\\"watches\\":14}" string)';
  assert.deepEqual(await bc.stats("mainnet", fakeRPC(out)), { posted: 1, watches: 14 });
});

test("live: StatsJSON on mainnet", { skip: !process.env.LIVE }, async () => {
  const s = await bc.stats("mainnet");
  assert.ok(typeof s.watches === "number");
});
