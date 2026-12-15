// Regenerate the ICO from the same SVG used by the workbench.
import {chromium} from "playwright-core";
import {readFile,writeFile} from "node:fs/promises";
const svg=await readFile(new URL("../../public/handoff.svg",import.meta.url),"utf8");
const browser=await chromium.launch({channel:"msedge",headless:true});
try {
  const page=await browser.newPage({viewport:{width:256,height:256}});
  const sizes=[16,20,24,32,40,48,64,96,128,256];
  const dir=Buffer.alloc(6+16*sizes.length),images=[];
  dir.writeUInt16LE(1,2);
  dir.writeUInt16LE(sizes.length,4);
  let pos=dir.length;
  for(const [i,size] of sizes.entries()){
    await page.setContent('<style>body{margin:0}svg{width:'+size+'px;height:'+size+'px}</style>'+svg);
    const png=await page.screenshot({clip:{x:0,y:0,width:size,height:size},omitBackground:true});
    const offset=6+16*i;
    dir[offset]=dir[offset+1]=size%256;
    dir.writeUInt16LE(1,offset+4);
    dir.writeUInt16LE(32,offset+6);
    dir.writeUInt32LE(png.length,offset+8);
    dir.writeUInt32LE(pos,offset+12);
    images.push(png);
    pos+=png.length;
  }
  await writeFile(new URL("../../public/favicon.ico",import.meta.url),Buffer.concat([dir,...images]));
} finally {await browser.close()}
