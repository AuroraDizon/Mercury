// Draws icon.png (icon-small.svg up to 64) at each size: node tools/icon.js, then python3 tools/ico.py
const {chromium} = require("playwright"), fs = require("fs");
(async () => { const b = await chromium.launch(), p = await b.newPage(), big = `<img src="data:image/png;base64,${fs.readFileSync("icon.png", "base64")}">`, small = fs.readFileSync("icon-small.svg", "utf8"); fs.mkdirSync("/tmp/ico", {recursive: true});
  for (const s of [16, 20, 24, 32, 40, 48, 64, 128, 256]){ await p.setViewportSize({width: s, height: s}); await p.setContent(`<style>*{margin:0}svg,img{display:block;width:${s}px;height:${s}px}</style>` + (s > 64 ? big : small)); await p.screenshot({path: `/tmp/ico/${s}.png`, omitBackground: true}); }
  await b.close(); })();
