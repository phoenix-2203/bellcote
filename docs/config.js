// Shared by the site and the signing page. Both networks live here; `live`
// picks the one the site shows. A link can choose with ?net=gnoland-1 or
// ?net=onyx-1, which is how the relay's buttons reach the right chain.
(function () {
  const NETWORKS = {
    "gnoland-1": {
      realm: "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v2",
      chain: { id: "gnoland-1", name: "Gno.land", label: "Gno.land mainnet", rpc: "https://rpc.gno.land:443", web: "https://gno.land" },
      indexer: "https://indexer.gno.land/graphql/query",
      testnet: false
    },
    "onyx-1": {
      realm: "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v2",
      chain: { id: "onyx-1", name: "Gno.land Onyx", label: "the Onyx testnet", rpc: "https://rpc.onyx.testnets.gno.land:443", web: "https://onyx.testnets.gno.land" },
      indexer: "https://indexer.onyx.testnets.gno.land/graphql/query",
      testnet: true
    }
  };
  // Switch to "gnoland-1" once bell/v2 is deployed on mainnet.
  const live = "onyx-1";

  let asked = "";
  try { asked = new URLSearchParams(location.search).get("net") || ""; } catch (e) {}
  const id = NETWORKS[asked] ? asked : live;
  window.BELLCOTE = Object.assign({}, NETWORKS[id], {
    networks: NETWORKS,
    live,
    telegram: "BellcoteBot",   // bot username without @
    discord: "https://discord.com/oauth2/authorize?client_id=1580268547677102112&scope=bot+applications.commands&permissions=84992",    // adds the bot to a server: view channels, send messages, embed links, read history
    github: "https://github.com/phoenix-2203/bellcote",
    demo: "https://youtu.be/aL-eaziLo_s" // demo video URL
  });
})();
