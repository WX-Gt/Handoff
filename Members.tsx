import {useEffect,useState,useRef} from "react";
import type {Project} from "./Projects";

type Profile={Skills:string;Availability:string;Capacity:number};
type Person={Name:string;Profile:Profile;Device?:{Name:string;Seen:string};Online:boolean;Load:number;Running:number;Review:number;Delivered:number;Merged:number;FirstPass:number;Returns:number};
type Directory={members:Person[];address:string;pin:string};
type Task={id:string;title:string;status:string;owner:string;dispatchId?:string};
export function Members({project,me,api,tasks,open}:{project:Project;me:string;api:<T>(url:string,body:unknown)=>Promise<T>;tasks:Task[];open:(id:string)=>void}){
 const [data,set]=useState<Directory>(),[err,fail]=useState(""),[code,show]=useState(""),[edit,toggle]=useState(false),[busy,wait]=useState(false);
 const seq=useRef(0);
 async function request(action="list",body={}){
 const n=++seq.current;
 if(action!=="list")wait(true);
 try{
 const reply=await api<Directory & {code?:string}>("/api/members",{projectId:project.id,action,...body});
 if(action==="invite")show(reply.code||"");
 else if(n===seq.current)set(reply);
 if(action==="save")toggle(false);
 if(action==="revoke")show("");
 fail("");
 }catch(e){fail((e as Error).message)}finally{if(action!=="list")wait(false)}
 }
 useEffect(()=>{request();const timer=setInterval(()=>{if(!document.hidden)request()},10000);return()=>clearInterval(timer)},[]);
 useEffect(()=>{if(code){const timer=setTimeout(()=>show(""),300000);return()=>clearTimeout(timer)}},[code]);
 const people=data?.members||[],mine=people.find(m=>m.Name===me)?.Profile;
 const [system,choose]=useState("Linux");
 const command=(system==="Linux"?"./handoff-runner-linux-amd64":".\\handoff-runner.exe")+" -server "+data?.address+" -pin "+data?.pin;
 return <section className="dc members" aria-label="成员与设备">
  <div className="dc-row dc-heading"><div><small>{project.name}　/　{people.filter(m=>m.Online).length} 台在线 · {people.length} 位成员</small><h2>成员与设备</h2></div>
  <div className="dc-row"><button onClick={()=>toggle(!edit)}>{edit?"收起资料":"编辑我的资料"}</button><button onClick={()=>request()}>刷新</button></div></div>
  {err&&<p role="alert">{err}</p>}
  {edit&&mine&&<form className="dc-plan" onSubmit={e=>{e.preventDefault();const f=new FormData(e.currentTarget);request("save",{profile:{Skills:f.get("skills"),Availability:f.get("time"),Capacity:Number(f.get("limit"))}})}}>
    <label>技术与擅长领域<input name="skills" maxLength={160} defaultValue={mine.Skills} placeholder="Go、数据建模、接口设计"/></label>
    <label>可用时间<input name="time" maxLength={120} defaultValue={mine.Availability} placeholder="工作日 10–18 点 · 北京时间"/></label>
    <label>并行任务上限<input name="limit" type="number" required min={0} max={100} defaultValue={mine.Capacity}/></label>
    <button className="primary" disabled={busy}>保存资料</button> <small>仅在当前项目展示，填 0 表示未设置上限。</small>
  </form>}
  {data?.address&&<details className="dc-report"><summary>旧版远程执行设备 · {data.address}</summary>
   <p>在对应设备运行命令，再输入当前账号的登录码。重新登录将替换本项目中的旧连接。</p>
   <label>设备系统<select value={system} onChange={e=>choose(e.target.value)}><option>Linux</option><option>Windows</option></select></label>
   <code>{command}</code>
   <button type="button" onClick={async()=>{try{await navigator.clipboard.writeText(command)}catch{fail("请手动复制命令")}}}>复制启动命令</button>{" "}
   <button disabled={busy} onClick={()=>request("invite")}>生成一次性登录码</button>
   {code&&<div><code>{code}</code><small>仅供 {me} 登录 · 5 分钟有效 · 请勿转发</small> <button onClick={()=>show("")}>隐藏</button></div>}
   <p>仅用于已有远程执行任务。新任务请在详情中使用「换设备接续」。</p>
  </details>}
  <div className="dc-grid">{people.map(m=>{
   const d=m.Device,p=m.Profile;
   const jobs=tasks.filter(t=>t.owner===m.Name&&t.status!=="delivered"&&t.id!==t.dispatchId);
   return <article key={m.Name} className="dc-plan">
   <div className="dc-row"><h3>{m.Name}{m.Name===me&&<small>　我</small>}</h3><span className={m.Online?"member-online":""}>{m.Online?"● 在线":d?"执行设备离线":"未连接执行设备"}</span></div>
   <p>{p.Skills||"尚未填写擅长领域"}</p>
   <small>可用时间　{p.Availability||"未填写"}</small>
   <div className="member-load"><div className="dc-row"><span>当前负载　{m.Load}{p.Capacity?" / "+p.Capacity:""} 项</span><small>执行中 {m.Running}　待验收 {m.Review}</small></div>
   {p.Capacity>0&&<progress value={m.Load} max={p.Capacity} aria-label={m.Name+" 的任务负载"}/>}
   {jobs.length>0&&<details><summary>查看在手任务</summary>{jobs.map(t=><div key={t.id}><button onClick={()=>open(t.id)}>{t.title}</button></div>)}</details>}</div>
   {d?<><div className="dc-row"><span>{d.Name}</span><small>心跳 {new Date(d.Seen).toLocaleTimeString()}</small></div>

    {(m.Name===me||project.manager===me)&&<button disabled={busy} onClick={()=>{if(confirm("断开 "+m.Name+" 的设备？执行中的任务将中止接收。"))request("revoke",{name:m.Name})}}>断开设备</button>}</>:<small>尚未接入远程执行设备。本机文件交接仍可使用，换设备请在任务中选择「换设备接续」。</small>}
   <footer><small>已验收 {m.Delivered}　已合入 {m.Merged}　退回 {m.Returns} 次</small>
    <div>{m.Delivered?"一次通过 "+m.FirstPass+" / "+m.Delivered+" · "+Math.round(100*m.FirstPass/m.Delivered)+"%":"暂无验收记录"}</div></footer>
   </article>
  })}</div>
  <p><small>统计限当前项目，排除汇总任务。一次通过指验收前未被退回。</small></p>
 </section>
}
