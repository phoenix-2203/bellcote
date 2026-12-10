// Shared by the site and the signing page. Switch realm here when a new
// Bellcote version is deployed; bot usernames power the "Set up" buttons.
window.BELLCOTE = {
  realm: "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v2",
  chain: { id: "onyx-1", name: "Gno.land Onyx", rpc: "https://rpc.onyx.testnets.gno.land:443", web: "https://onyx.testnets.gno.land" },
  indexer: "https://indexer.onyx.testnets.gno.land/graphql/query",
  telegram: "BellcoteBot",   // bot username without @
  discord: "https://discord.com/oauth2/authorize?client_id=1580268547677102112&scope=bot+applications.commands&permissions=84992",    // adds the bot to a server: view channels, send messages, embed links, read history
  github: "https://github.com/phoenix-2203/bellcote",
  demo: ""        // demo video URL
};
