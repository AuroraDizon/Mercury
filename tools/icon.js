// Draws icon.svg at each size: node tools/icon.js, then python3 tools/ico.py
const {chromium} = require("playwright"), fs = require("fs");
(async () => { const b = await chromium.launch(), p = await b.newPage(), svg = fs.readFileSync("icon.svg", "utf8"); fs.mkdirSync("/tmp/ico", {recursive: true});
  for (const s of [16, 20, 24, 32, 40, 48, 64, 128, 256]){ await p.setViewportSize({width: s, height: s}); await p.setContent(`<style>*{margin:0}svg{display:block;width:${s}px;height:${s}px}</style>` + svg); await p.screenshot({path: `/tmp/ico/${s}.png`, omitBackground: true}); }
  await b.close(); })();
