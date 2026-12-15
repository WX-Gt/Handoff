// Explicit real-CLI acceptance run; creates accounts and two tasks on the local team instance.
import assert from 'node:assert/strict';import{randomUUID}from'node:crypto';
const base='http://127.0.0.1:8767', suffix=randomUUID().slice(0,8);
async function request(path,body,cookie){return fetch(base+path,{method:body?'POST':'GET',headers:{'Content-Type':'application/json',...(cookie?{Cookie:cookie}:{})},body:body&&JSON.stringify(body)})}
async function account(prefix){let name=prefix+suffix,password=randomUUID();let r=await request('/api/register',{name,password});assert.equal(r.status,200);r=await request('/api/login',{name,password});assert.equal(r.status,200);return r.headers.get('set-cookie').split(';')[0]}
const a=await account('发布演示-'),b=await account('前端演示-');assert.equal((await request('/api/board')).status,401);
async function act(c,action,data={},status=200){let r=await request('/api/action',{action,...data},c);let d=await r.json();assert.equal(r.status,status,JSON.stringify(d));return d}
for(const [i,title,criteria,marker] of [[1,'完善前端交付权限说明','在任务列表顶部添加固定说明「认领人负责最终验收」，保持原有功能。','认领人负责最终验收'],[2,'改善队列等待提示','在排队提示中使用「前端任务已进入执行队列」，保留上次已批准的权限说明。','前端任务已进入执行队列']]){
const {id}=await act(a,'create',{title,criteria});await act(b,'claim',{id});await act(a,'claim',{id},409);await act(a,'queue',{id},409);await act(b,'queue',{id});console.log('Queued',id);
let t;for(let n=0;n<260;n++){let r=await request('/api/board',null,b);t=(await r.json()).tasks.find(x=>x.id===id);if(['failed','review'].includes(t.status))break;await new Promise(r=>setTimeout(r,2000))}
assert.equal(t.status,'review',t.error);const v=t.versions.at(-1);assert.equal(v.mode,'claude-code');assert.ok(v.body.includes(marker));if(i===2){assert.ok(v.body.includes('认领人负责最终验收'));assert.match(v.summary,/已批准版本/)}
await act(a,'approve',{id,version:1},409);await act(b,'approve',{id,version:1});let file=await request('/delivery/'+id,null,b);assert.equal(file.status,200);assert.equal(await file.text(),v.body);console.log('Delivered',i,id,v.summary);
}
