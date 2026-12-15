import {useEffect,useRef,useState} from "react";
import {desktop} from "./desktop";
import {useNetwork} from "./NetworkSettings";
type Check={ok:boolean;route:string;message:string;ms:number};
import {phases,type Phase,type Project} from "./Projects";

type API=<T>(path:string,body?:unknown)=>Promise<T>;
type Job={key:string;phase:Phase;title:string;criteria:string;agent:string;lane:string;role:string;effort:string;needs:string[]};
const sections={goal:"项目定位与成功标准",requirements:"需求与待确认事项",architecture:"总体架构",memory:"项目记忆",now:"当前重点",next:"下一阶段",later:"长期方向",risks:"风险与应对"};
type Field=keyof typeof sections;
type Draft=Record<Field,string>&{base:string;jobs:Job[]};
type Pool={id:string;revision:number;engine:string;jobs:Job[];requirements:string;risks:string;ids:Record<string,string>};
type Preview={prompt:string;base:string};
type Row={id:string;status:string;title:string;workMode?:string;mergedAt?:string;versionCount?:number};
const lanes:Record<string,string>={document:"文档评估",frontend:"前端开发",backend:"后端开发"};
const agents:Record<string,string>={external:"外部 Agent",codex:"Codex",claude:"Claude Code"};
const engines:Record<string,string>={external:"外部 Agent · 复制提示词","device-codex":"本机 · Codex","device-claude":"本机 · Claude Code",codex:"服务端 · Codex",claude:"服务端 · Claude Code",api:"服务端 · 模型 API",local:"本地模板 · 不调用模型"};
const labels:Record<string,string>={ready:"已认领",review:"待验收",merge:"待合入",delivered:"已交付",open:"待认领",running:"执行中",queued:"排队中",failed:"执行失败"};
const endpoint="/api/planning",device="/api/local/planning";
export function PlannerChoice({value,change,available}:{value:string;change:(s:string)=>void;available?:string[]}){
 return <label>主 Agent<select aria-label="主 Agent" value={value} onChange={e=>change(e.target.value)}>
  {!available&&<option value="">暂不规划</option>}
  {Object.entries(engines).filter(([key])=>desktop||!key.startsWith("device-")).map(([key,title])=>{
   const unavailable=available&&!available.includes(key);
   return <option key={key} value={key} disabled={!!unavailable}>{title}{unavailable?"（不可用）":""}</option>
  })}
 </select></label>
}

function progress(pool:Pool|null,tasks:Row[]){
 const index=new Map(tasks.map(t=>[t.id,t]));
 const state=(k:string)=>{
  const t=index.get(pool!.ids[k]);
  return t?.status==="delivered"&&t.workMode==="develop"&&!t.mergedAt?"merge":t?.status;
 };
 return (pool?.jobs||[]).map(j=>({...j,status:state(j.key),blocked:j.needs.filter(k=>state(k)!=="delivered")}));
}
function advice(rows:ReturnType<typeof progress>){
 const first=(status:string)=>rows.find(r=>r.status===status);
 const failed=first("failed"),review=first("review"),merge=first("merge");
 const ready=rows.filter(j=>!j.status&&!j.blocked.length);
 if(failed)return "「"+failed.title+"」执行失败，建议先复核失败原因，再安排依赖任务。";
 if(review)return "「"+review.title+"」待验收，建议核对交付物和验收标准。";
 if(merge)return "「"+merge.title+"」待合入，合入后才能推进后续任务。";
 if(ready.length)return ready.length+" 项可发布"+(ready.some(j=>j.needs.length)?"，前置交付已就绪。":"，建议先确认分工和验收标准。");
 if(rows.length&&rows.every(r=>r.status==="delivered"))return "本轮已全部交付，建议复盘风险并规划下一阶段。";
 if(rows.some(j=>j.blocked.length))return "等待前置任务完成，可在任务池核对依赖关系。";
 return "已发布任务正在推进。";
}

type Props={initialGoal:string;project:Project;tasks:Row[];api:API;reload:()=>Promise<void>;solo:boolean;launch:string|null;setLaunch:(value:string|null)=>void;open:(id:string)=>void;showNotice:boolean};
export function PlanningHub({initialGoal,project:p,tasks,api,reload,solo,launch,setLaunch,open,showNotice}:Props){
 const [pool,setPool]=useState<Pool|null>(null),[available,setAvailable]=useState(["external","local"]);
 const {useProxy,settings}=useNetwork();
 const [check,setCheck]=useState<Check>();
 const [supported,canCheck]=useState(false),[checking,setChecking]=useState(false);
 const [error,fail]=useState(""),[busy,work]=useState(""),[note,tell]=useState("");
 const [stage,go]=useState<"setup"|"review"|"pool">("setup");
 const [engine,pick]=useState("external"),[instructions,describe]=useState("");
 const [memory,include]=useState(false),[files,attach]=useState<string[]>([]);
 const [preview,show]=useState<Preview>(),[raw,input]=useState(""),[draft,edit]=useState<Draft>();
 const [selection,select]=useState<string[]>([]);
 const [watch,monitor]=useState(0),[automatic,suggest]=useState<{d:Draft;engine:string}|null>(null);
 const [watchNote,report]=useState("");
 const dialog=useRef<HTMLDialogElement>(null),request=useRef(0);
 const args={projectId:p.id,revision:p.revision};
 const basis={...args,instructions,files,memory};
 const rows=progress(pool,tasks);
 const changed=!!pool&&pool.revision!==p.revision;
 const hint=changed?"规划版本已变化，请重新核对任务池后再发布。":advice(rows);
 const ready=rows.filter(j=>!j.status&&!j.blocked.length);
 const stamp=JSON.stringify(tasks.map(t=>[t.id,t.status,t.mergedAt,t.versionCount]));
 const watchGeneration=useRef(0),reviewing=useRef(false);
 useEffect(()=>()=>{watchGeneration.current++},[p.id,p.revision]);
 const previous=useRef(stamp), lastLaunch=useRef<string|null>(null);
 const enginesHere=available.includes(engine);
 useEffect(()=>{setCheck(undefined);fail("")},[engine,useProxy,launch]);
 const model=engine!=="external"&&engine!=="local";
 const source=p.execution?.resources.filter(r=>r.kind==="source"&&r.hash)||[];
 function reset(){show(undefined);input("");edit(undefined);fail("");tell("")}
 function setup(){watchGeneration.current++;reset();go("setup");monitor(0);suggest(null);report("")}
 function close(){
  if(busy)return;
  if(stage==="review"&&draft&&!window.confirm("放弃未保存的规划草稿？"))return;
  setLaunch(null);dialog.current?.close();
 }
 useEffect(()=>{
  const opening=launch!==null&&lastLaunch.current!==launch;
  lastLaunch.current=launch;
  const n=++request.current;
  const state={projectId:p.id,action:"state"};
  Promise.all([api<{pool:Pool|null;engines:string[]|null}>(endpoint,state),desktop?api<{engines:string[]|null;networkCheck?:boolean}>(device,state).catch(()=>null):null]).then(([v,local])=>{
   if(n!==request.current)return;
   canCheck(!!local?.networkCheck);setPool(v.pool);setAvailable(["external","local",...(v.engines||[]),...(local?.engines||[])]);
   if(opening){
    pick(launch||v.pool?.engine||"external");select([]);
    go(v.pool&&!launch?"pool":"setup");
   }
  }).catch(e=>{if(n===request.current)fail(e.message)});
  return ()=>{request.current++}
 },[p.id,p.revision,launch]);
 useEffect(()=>{
  if(launch===null)return;
  reset();describe(initialGoal);include(false);attach([]);go(pool&&!launch?"pool":"setup");pick(launch||pool?.engine||"external");
  dialog.current?.showModal();
 },[launch]);
 useEffect(()=>{if(dialog.current)dialog.current.scrollTop=0},[stage]);
 async function checkConnection(agent:string){
  if(!supported)throw Error("请更新本机 Handoff 代理后再检测连接。");
  setChecking(true);setCheck(undefined);
  try{
   const result=await api<Check>(device,{action:"check",projectId:p.id,engine:agent,useProxy});
   setCheck(result);
   return result;
  }finally{setChecking(false)}
 }
 async function generate(agent:string,context:typeof basis,v:Preview,reply=""){
  let method=agent;
  if(agent.startsWith("device-")){
   const health=await checkConnection(agent);
   if(!health.ok)throw Error(health.message+"，未调用模型。");
   const result=await api<{reply:string}>(device,{...context,useProxy,action:"generate",engine:agent,base:v.base});
   reply=result.reply;method="external";
  }
  return api<Draft>(endpoint,{...context,action:"generate",engine:method,base:v.base,reply});
 }
 // The owner can authorize a limited number of reviews for this open project.
 // They never include source attachments or project memory, or write a plan.
 useEffect(()=>{
  if(previous.current===stamp)return;
  if(busy)return;
  if(!watch||!pool||changed||automatic||stage==="review"||reviewing.current||!available.includes(pool.engine)){
   previous.current=stamp;return;
  }
  const timer=window.setTimeout(async()=>{
   previous.current=stamp;
   reviewing.current=true;
   const n=watchGeneration.current;
   monitor(x=>Math.max(0,x-1));report("正在复盘进度…");
   const context={...args,memory:false,files:[],instructions:"进度发生变化。基于现有规划复盘阻塞、风险及下一批工作，保留未发布的有效分工。"};
   try{
    const v=await api<Preview>(endpoint,{...context,action:"preview"});
    if(watchGeneration.current!==n)return;
    const d=await generate(pool.engine,context,v);
    if(watchGeneration.current===n){suggest({d,engine:pool.engine});report("主 Agent 已生成复盘建议，待审阅。")}
   }catch(e){if(watchGeneration.current===n)report("复盘未完成。"+(e as Error).message)}finally{reviewing.current=false}
  },3500);
  return ()=>window.clearTimeout(timer);
 },[stamp,watch,changed,busy,stage,automatic,pool,available,useProxy,supported]);
 async function run(label:string,fn:()=>Promise<void>){
  if(busy)return;
  work(label);fail("");tell("");
  try{await fn()}catch(e){fail((e as Error).message)}finally{work("")}
 }
 async function accept(){
  if(!draft)return;
  if(pool&&rows.some(j=>!j.status)&&!window.confirm("新任务池将替换本轮未发布的任务。已发布任务及交付历史保留，是否继续？"))return;
  const saved=await api<Pool>(endpoint,{...basis,engine,action:"accept",base:draft.base,draft});
  setPool(saved);select([]);go("pool");edit(undefined);suggest(null);monitor(0);report("");
  tell("已保存规划 v"+saved.revision+"，任务尚未发布。");await reload();
 }
 async function publish(){
  if(!pool||!selection.length)return;
  await api(endpoint,{...args,pool:pool.id,action:"publish",keys:selection});
  tell("已发布 "+selection.length+" 项任务，"+(solo?"由你认领。":"等待成员认领。"));select([]);await reload();
 }
 function reviewAuto(){
  if(!automatic)return;
  pick(automatic.engine);describe("进度发生变化。基于现有规划复盘阻塞、风险及下一批工作，保留未发布的有效分工。");
  attach([]);include(false);edit(automatic.d);go("review");fail("");tell("");
 }
 const displayed=watchNote|| (automatic?"主 Agent 已生成复盘建议，待审阅。":hint);
 return <>
  {pool&&showNotice&&<div className="pc-banner plan-banner"><span>主 Agent · {displayed}</span><button onClick={()=>setLaunch("")}>查看任务池 →</button></div>}
  {launch!==null&&<dialog ref={dialog} className="pr-editor plan-studio" aria-labelledby="studio-title" onCancel={e=>{e.preventDefault();close()}}>
   <div className="pr-inline"><small>{p.name}　/　规划 v{p.revision}</small><button type="button" disabled={!!busy} onClick={close}>关闭</button></div>
   <h2 id="studio-title">{stage==="pool"?"规划任务池":stage==="review"?"审阅项目规划":"主 Agent 规划"}</h2>
   <fieldset disabled={!!busy}>
   {stage==="setup"&&<>
    <p>从项目目标出发，生成需求、架构、三阶段路线和带依赖的任务。先审阅，再决定是否发布。</p>
    <PlannerChoice value={engine} available={available} change={s=>{pick(s);reset()}}/>
    {!enginesHere&&<p role="alert">此执行方式当前不可用，请检查安装与服务配置，或选择其他方式。</p>}
    {engine.startsWith("device-")&&enginesHere&&<div className="net-check">
     <div className="net-row">
      <span>连接检测</span>
      <button type="button" disabled={checking||!supported} onClick={()=>run("正在检测连接",async()=>{await checkConnection(engine)})}>检测连接</button>
      <button type="button" onClick={settings}>网络设置</button>
     </div>
     <small role="status" data-ok={check?.ok}>{!supported?"请更新本机代理以启用连接检测。":checking?"正在检查 CLI 登录状态和网络…":check?[check.message,check.route,check.ms+" ms"].filter(Boolean).join(" · "):(useProxy?"优先使用代理":"直连")+" · 生成前自动检测，不消耗模型额度。"}</small>
     {check&&<small>仅验证本机登录和服务可达性，未验证模型权限或剩余额度。</small>}
    </div>}
    <label>目标、资源与约束<textarea rows={3} maxLength={3000} value={instructions} placeholder={p.goal||"写下目标用户、首版范围、可用成员、工期与技术约束"} onChange={e=>{describe(e.target.value);reset()}}/></label>
    {p.goal&&<details><summary>已保存的项目目标</summary><pre>{p.goal}</pre></details>}
    <small>默认使用项目名称、目标、架构、技术栈、发展路线、任务进度及已有任务池摘要。请先核对是否适合发送。</small>
    {p.memory&&<label className="plan-check"><input type="checkbox" checked={memory} onChange={e=>{include(e.target.checked);reset()}}/>加入项目记忆</label>}
    <details><summary>源码附件 · 已选 {files.length} / 3</summary>
     <small>只可选择项目配置中已上传的源码附件，每份截取前 3000 字。关联本机目录不会自动分享源码。</small>
     {source.map(f=><label className="plan-check" key={f.path}><input type="checkbox" checked={files.includes(f.path)} disabled={files.length>=3&&!files.includes(f.path)} onChange={e=>{attach(e.target.checked?[...files,f.path]:files.filter(x=>x!==f.path));reset()}}/>{f.path}</label>)}
    </details>
    {preview&&<>
     <details open><summary>完整提示词与分析依据</summary><pre>{preview.prompt}</pre></details>
     {engine==="external"?<>
      <button onClick={()=>run("复制中",async()=>{await navigator.clipboard.writeText(preview.prompt);tell("已复制，请交给可信的主 Agent。")})}>复制规划提示词</button>
      <label>粘贴规划 JSON<textarea rows={5} value={raw} onChange={e=>input(e.target.value)}/></label>
     </>:<small>{model?"将使用所选账号和模型额度，生成结果需确认后才会保存。":"仅使用固定模板与关键词生成起点，不进行源码分析。"}</small>}
    </>}
    <div className="plan-buttons">
     {pool&&<button onClick={()=>{reset();go("pool")}}>返回任务池</button>}
     {!preview?<button className="primary" disabled={!enginesHere||!p.goal.trim()&&!instructions.trim()} onClick={()=>run("整理依据中",async()=>show(await api<Preview>(endpoint,{...basis,action:"preview"})))}>预览规划依据</button>
     :<button className="primary" disabled={!enginesHere||engine.startsWith("device-")&&!supported||engine==="external"&&!raw.trim()} onClick={()=>run("正在生成项目规划",async()=>{edit(await generate(engine,basis,preview,raw));go("review")})}>{checking?"正在检测连接…":engine==="external"?"校验并预览":"生成项目规划"}</button>}
     {preview&&<button onClick={reset}>重新读取依据</button>}
    </div>
   </>}
   {stage==="review"&&draft&&<>
    <p>{engines[engine]} · 共 {draft.jobs.length} 项任务。确认后更新项目规划及任务池，发布仍需单独确认。</p>
    {(Object.keys(sections) as Field[]).map(k=><details key={k} open={k==="goal"}>
     <summary>{sections[k]}{k in p&&p[k as keyof Project]!==draft[k]?" · 已调整":""}</summary>
     {k in p&&p[k as keyof Project]&&p[k as keyof Project]!==draft[k]?<pre>原文　{String(p[k as keyof Project])}</pre>:null}
     <textarea aria-label={sections[k]} rows={4} maxLength={8000} value={draft[k]} onChange={e=>edit({...draft,[k]:e.target.value})}/>
    </details>)}
    <h3>任务与依赖</h3>
    {draft.jobs.some(j=>tasks.some(t=>t.title===j.title))&&<p role="alert">部分标题与看板已有任务重复，请核对并移除不需要再次发布的工作。</p>}
    <JobEditor jobs={draft.jobs} update={jobs=>edit({...draft,jobs})}/>
    <div className="plan-buttons"><button onClick={()=>{go("setup");reset()}}>返回调整</button>
     <button className="primary" onClick={()=>run("正在保存",accept)}>确认规划并保存任务池</button></div>
   </>}
   {stage==="pool"&&pool&&<>
    <div className="plan-summary"><small>{engines[pool.engine]} · v{pool.revision}　已交付 {rows.filter(j=>j.status==="delivered").length} / {rows.length}</small><p>{hint}</p>
    {watchNote&&<small>{watchNote}</small>}
    {automatic&&<><button onClick={reviewAuto}>审阅复盘建议</button> <button onClick={()=>{suggest(null);report("")}}>忽略本次建议</button></>}
    </div>
    {changed&&<details><summary>复核新版本并沿用原任务池</summary>
     <pre>{[p.goal,p.architecture,p.now,p.next,p.later,p.memory].filter(Boolean).join("\n\n")}</pre>
     <button onClick={()=>run("正在核对",async()=>{
       if(!window.confirm("确认现有分工和依赖仍适用于当前规划 v"+p.revision+"？已有交付和任务不变。"))return;
       setPool(await api<Pool>(endpoint,{...args,action:"reconfirm",pool:pool.id}));select([]);monitor(0);suggest(null);report("");
     })}>确认沿用原任务池</button></details>}
    <details><summary>需求范围与风险</summary><pre>{pool.requirements+"\n\n"+pool.risks}</pre></details>
    {rows.map(j=><section className="plan-job" key={j.key}>
     <div className="pr-inline">
      <label className="plan-check">{!j.status&&<input type="checkbox" disabled={changed||!!j.blocked.length} checked={selection.includes(j.key)} onChange={e=>select(e.target.checked?[...selection,j.key]:selection.filter(k=>k!==j.key))}/>}{j.key}　{j.title}</label>
      {j.status?<button onClick={()=>{setLaunch(null);open(pool.ids[j.key])}}>{labels[j.status]||j.status} →</button>:<small>{j.blocked.length?"等待 "+j.blocked.join("、"):"可发布"}</small>}
     </div>
     <small>{phases[j.phase]} · {lanes[j.lane]} · {j.role} · {agents[j.agent]} · {j.effort}</small>
     <details><summary>验收标准{j.needs.length?" · 前置 "+j.needs.join("、"):""}</summary><pre>{j.criteria}</pre></details>
    </section>)}
    <small>推荐分工仅供认领时参考。任务使用文件交接，不自动执行或授予写入权限。</small>
    <div className="plan-buttons">
     <button onClick={setup}>重新规划</button>
     <button disabled={changed||!ready.length} onClick={()=>select(ready.map(j=>j.key))}>选择全部可发布项</button>
     <button className="primary" disabled={changed||!selection.length} onClick={()=>run("正在发布",publish)}>发布所选任务（{selection.length}）</button>
    </div>
    {!changed&&!["local","external"].includes(pool.engine)&&available.includes(pool.engine)&&<details><summary>自动复盘{watch?" · 剩余 "+watch+" 次":""}</summary>
     <small>开启后，在当前项目页面内，进度变化会调用 {engines[pool.engine]}，最多 3 次，消耗模型额度。使用默认规划依据，不附加项目记忆和源码。切换项目或刷新即停止，建议需手动采纳。</small>
     <button onClick={()=>{watchGeneration.current++;monitor(watch?0:3);report("")}}>{watch?"停止自动复盘":"开启自动复盘"}</button>
    </details>}
   </>}
   </fieldset>
   {busy&&<p role="status">{busy}…</p>}{note&&<p role="status">{note}</p>}{error&&<p role="alert">{error}</p>}
  </dialog>}
 </>
}

function JobEditor({jobs,update}:{jobs:Job[];update:(j:Job[])=>void}){
 return <>
 {jobs.map((j,i)=>{
  const patch=(fields:Partial<Job>)=>update(jobs.map((v,k)=>k===i?{...v,...fields}:v));
  return <details className="plan-job" key={j.key}><summary>{j.key}　{j.title||"新任务"} · {phases[j.phase]}{j.needs.length?" · 依赖 "+j.needs.join("、"):""}</summary>
   <label>任务标题<input maxLength={160} value={j.title} onChange={e=>patch({title:e.target.value})}/></label>
   <div className="plan-columns">
    <label>阶段<select value={j.phase} onChange={e=>patch({phase:e.target.value as Phase})}>{Object.entries(phases).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></label>
    <label>类型<select value={j.lane} onChange={e=>patch({lane:e.target.value})}>{Object.entries(lanes).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></label>
    <label>推荐 Agent<select value={j.agent} onChange={e=>patch({agent:e.target.value})}>{Object.entries(agents).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></label>
    <label>推荐角色<input maxLength={80} value={j.role} onChange={e=>patch({role:e.target.value})}/></label>
    <label>工作量<input maxLength={60} value={j.effort} onChange={e=>patch({effort:e.target.value})}/></label>
   </div>
   <label>验收标准<textarea rows={3} maxLength={3000} value={j.criteria} onChange={e=>patch({criteria:e.target.value})}/></label>
   {i>0&&<small>前置任务 · 仅可选择排在本项之前的任务</small>}
   {jobs.slice(0,i).map(x=><label className="plan-check" key={x.key}><input type="checkbox" checked={j.needs.includes(x.key)} onChange={e=>patch({needs:e.target.checked?[...j.needs,x.key]:j.needs.filter(k=>k!==x.key)})}/>{x.key}　{x.title}</label>)}
   <button disabled={jobs.length===1||jobs.some(x=>x.needs.includes(j.key))} onClick={()=>update(jobs.filter(x=>x.key!==j.key))}>移除任务</button>
  </details>
 })}
 <button disabled={jobs.length>=12} onClick={()=>{
  let n=jobs.length+1;while(jobs.some(j=>j.key==="T"+n))n++;
  update([...jobs,{key:"T"+n,phase:"now",title:"",lane:"document",agent:"external",role:"",effort:"",criteria:"",needs:[]}])
 }}>添加任务</button>
 </>
}
