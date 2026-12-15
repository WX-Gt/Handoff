// A disposable team and project. Real models are opt-in.
import {createHash} from 'node:crypto';
import {spawn,spawnSync} from 'node:child_process';
import {mkdtempSync,writeFileSync,readFileSync,existsSync} from 'node:fs';
import {resolve,join} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';
import {createServer} from 'node:net';
import {once} from 'node:events';
import assert from 'node:assert/strict';

const transport=process.argv.includes("--transport");
const live=process.argv.includes("--live"),guest=process.argv.includes("--guest");
assert.ok(!(live&&transport));
if(guest&&!process.env.HANDOFF_TEST_RUNNER_ADDR)throw Error('Set HANDOFF_TEST_RUNNER_ADDR to the private host address and port for this test');
const data=mkdtempSync(resolve('.tools/runner-fixture-'));
const portServer=createServer();portServer.listen(0,"127.0.0.1");await once(portServer,"listening");
const port=String(portServer.address().port);portServer.close();await once(portServer,"close");
const url="http://127.0.0.1:"+port;
const env={...process.env,HANDOFF_TEAM:"1",HANDOFF_MEMORY:"local",HANDOFF_MODE:"team",HANDOFF_DATA:data,HANDOFF_PORT:port,HANDOFF_WRITEBACK_DIR:join(data,'published'),HANDOFF_PROJECT_TEMPLATE:"",HANDOFF_RUNNER_ADDR:guest?process.env.HANDOFF_TEST_RUNNER_ADDR:"127.0.0.1:0"};
const host=spawn(resolve('handoff-h11.exe'),[],{env,windowsHide:true,stdio:"inherit"});
const clients=[];
let browser;
const projectId="default";
async function register(name){
 let cookie;
 async function api(path,body){
 const res=await fetch(url+"/api/"+path,{method:body?"POST":"GET",body:body?JSON.stringify(body):undefined,headers:{"Content-Type":"application/json",...(cookie?{cookie}:{})}});
 cookie??=res.headers.get("set-cookie")?.split(";")[0];
 const reply=await res.json();
 if(!res.ok)throw Error(path+" "+reply.error);
 return reply;
 }
 await api("register",{name,password:crypto.randomUUID()});
 api.cookie=cookie;
 return api
}
try{
 for(let i=0;i<50;i++){try{if((await fetch(url+'/api/me')).ok)break}catch{}await sleep(150)}
 const hostApi=await register("林舟");
 const accounts=[await register("陈禾"),await register("许宁")];
 const source=["quota.go","Status.tsx"];
 const initial=["package demo\nfunc Quota() int { return -1 }\n","export function Status(){return <span>待接入</span>}\n"];
 const expected=["return 7","可使用"];
 const lanes=["backend","frontend"];
 const agents=["codex","claude"];
 source.forEach((s,i)=>writeFileSync(join(data,s),initial[i]));
 await hostApi("execution",{projectId,profile:{root:data,resources:source.map((path,i)=>({path,lane:lanes[i],kind:"source",write:true}))}});
 const goal="Runner 验收 · 后端接口返回 7，前端页面显示可使用";
 const plan=await hostApi("dispatch",{projectId,goal,action:"plan",planner:"local"});
 assert.equal(plan.steps.length,2);
 for(const [i,s] of plan.steps.entries()){
 assert.equal(s.agent,agents[i]);assert.equal(s.mode,"develop");
 s.criteria=i===0?"只把 return -1 改成 return 7，保持其他内容不变。":"只把 待接入 替换为 可使用，其他内容保持不变。";
 }
 const id=await hostApi("dispatch",{action:"publish",projectId,goal,...plan});
 const tasks=async()=> (await hostApi("board")).tasks.filter(t=>t.parent===id).sort((a,b)=>a.lane.localeCompare(b.lane));
 const jobs=await tasks();
 const list=()=>hostApi("members",{projectId,action:"list"});
 const {address,pin}=await list();
 assert.ok(address&&pin);
 console.log("isolated team",url,address,data);
 for(const [i,user] of accounts.entries()){
 const {code}=await user("members",{action:"invite",projectId});
 const args=["-server",address,"-pin",pin,"-device",guest&&i===1?"STS2-Test":"Local-"+agents[i],"-task",jobs[i].id,"-skills",i?"React、前端交互":"Go、业务接口","-available","工作日 10:00–18:00 UTC+8","-capacity","2","-wait","6m"];
 if(transport){
 const setup=join(data,i?"front.json":"back.json");
 writeFileSync(setup,JSON.stringify({address,pin,code,device:args[5],id:jobs[i].id,other:jobs[1-i].id,member:i?"许宁":"陈禾",agent:agents[i]}),{mode:0o600});
 if(guest&&i===1)continue;
 clients.push(spawn(resolve(".tools/exchange-test.exe"),["-test.v","-test.run","^TestExchange$","-exchange",setup],{windowsHide:true,stdio:"inherit"}));
 continue;
 }
 if(guest&&i===1){
 writeFileSync(join(data,"guest-input.txt"),code+"\n",{mode:0o600});
 writeFileSync(join(data,"guest-job.json"),JSON.stringify(args));
 continue;
 }
 const fake=resolve(".tools/runner-fake.exe");
 if(!live)assert.ok(existsSync(fake));
 const p=spawn(resolve("handoff-runner.exe"),args,{windowsHide:true,env:{...process.env,...(live?{}:{HANDOFF_CODEX_EXE:fake,HANDOFF_CLAUDE_EXE:fake})},stdio:["pipe","inherit","inherit"]});
 p.stdin.end(code+"\n");
 clients.push(p);
 }
 async function until(state,n){
 for(let i=0;i<n;i++){
 let ts=await tasks();
 if(ts.some(t=>t.status==="failed"))throw Error(ts.map(t=>t.error).join(" / "));
 if(ts.every(t=>t.status===state))return ts;
 if(clients.some(c=>c.exitCode>0))throw Error("runner failed");
 await sleep(500)
 }
 throw Error("timeout "+state)
 }
 const ready=await until("ready",guest?660:120);
 assert.deepEqual(ready.map(x=>x.owner),["陈禾","许宁"]);
 const m=await list();assert.equal(m.members.filter(x=>x.Online&&x.Load===1).length,2);
 assert.ok(!JSON.stringify(m).includes("secret"));
 console.log("PASS two distinct members and devices, project load");
 if(process.argv.includes("--browser")){
 const {chromium}=await import('playwright-core');
 browser=await chromium.launch({executablePath:"C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"});
 const page=await browser.newPage({viewport:{width:1366,height:870}});
 await page.context().addCookies([{url,name:"handoff_team",value:hostApi.cookie.split("=")[1]}]);
 await page.goto(url);
 await page.getByRole("button",{name:"成员与设备"}).click();
 await page.getByText("Go、业务接口",{exact:true}).waitFor();
 await page.screenshot({path:".tools/runner-members.png"});
 await page.setViewportSize({width:390,height:840});
 assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
 await page.screenshot({path:".tools/runner-mobile.png"});
 await browser.close();browser=null;
 }
 const grant=spawnSync(process.execPath,["workspace-access.mjs","team",id,"group"],{windowsHide:true,env,input:"develop\n",encoding:"utf8"});
 assert.equal(grant.status,0,grant.stderr);
 const review=await until("review",1600);
 for(const [i,t] of review.entries()){
 assert.equal(t.remote,true);
 assert.equal(t.versions.length,1);
 assert.ok(JSON.stringify(t.versions[0].memory).includes("GOAL-"));
 if(transport){
 const expectedHash=createHash("sha256").update(initial[i]).digest("hex");
 assert.equal(t.versions[0].body,"transfer-ok "+expectedHash);
 console.log("PASS received SHA-256",source[i],expectedHash);
 }
 assert.equal(readFileSync(join(data,source[i]),"utf8"),initial[i]);
 const w=t.versions[0].work;
 assert.equal(w.changes.length,1);
 assert.equal(w.changes[0].path,source[i]);assert.ok(w.changes[0].after.includes(expected[i]));
 const q={id:t.id,version:1,action:"approve"};
 await assert.rejects(accounts[i]("action",q));
 await assert.rejects(hostApi("action",{...q,action:"merge",baseline:w.baseline}));
 await hostApi("action",q);
 assert.equal(readFileSync(join(data,source[i]),"utf8"),initial[i]);
 await hostApi("action",{...q,action:"merge",baseline:w.baseline});
 assert.ok(readFileSync(join(data,source[i]),"utf8").includes(expected[i]));
 const archive=await fetch(url+"/delivery/"+t.id,{headers:{cookie:accounts[i].cookie}});
 assert.equal(archive.status,200);
 assert.ok(Buffer.from(await archive.arrayBuffer()).equals(readFileSync(join(data,"deliveries",t.id+"-v1.zip"))));
 console.log("PASS",t.owner,t.device,t.agent,w.checks[0],"review, merge and ZIP download")
 }
 const summary=await hostApi("tasks/"+id);
 assert.equal(summary.status,"review");
 assert.equal((summary.versions.at(-1).body.match(/已合入/g)||[]).length,2);
 await hostApi("action",{action:"approve",id,version:summary.versions.length});
 await sleep(700);
 assert.ok(clients.every(p=>p.exitCode===0));
 assert.equal((await list()).members.filter(x=>x.Merged===1&&x.FirstPass===1&&x.Load===0).length,2);
 console.log("PASS rollup, delivery and member quality");
}finally{await browser?.close();for(const p of clients)if(p.exitCode===null)p.kill();host.kill()}
