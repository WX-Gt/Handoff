import {statusKey} from "./TaskStatus";
import {useEffect,useState} from "react";
import type {Project} from "./Projects";
import type {Lane} from "./PromptComposer";
import type {Agent} from "./AgentSelection";

import {labels,type WorkMode} from "./WorkReview";

type Step={title:string;lane:Lane;agent:Agent;criteria:string;mode:WorkMode;resources:string[];claim:boolean};
type Plan={key:string;revision:number;executionVersion:number;steps:Step[]};
type Row={lane:Lane;inHandoff?:boolean;syncRun?:boolean;remote?:boolean;creator?:string;id:string;title:string;status:string;owner:string;parent?:string;agent?:Agent;dispatchId?:string;plannedMode?:WorkMode;workMode?:WorkMode;kitUpdated?:string;versionCount?:number;progress?:string;startedAt?:string;duration?:number;mergedAt?:string;tests?:string};
const lanes={backend:"后端开发",frontend:"前端开发",document:"文档评估"};
const status:Record<string,string>={open:"待认领",ready:"已认领",queued:"排队中",running:"执行中",review:"待验收",delivered:"已交付",failed:"执行失败"};
const blank:Step={lane:"document",title:"",criteria:"",agent:"external",mode:"",resources:[],claim:false};

function Timer({start}:{start:string}){
 const [now,set]=useState(Date.now);
 useEffect(()=>{const timer=setInterval(()=>set(Date.now()),1000);return()=>clearInterval(timer)},[]);
 return <> · {Math.max(0,Math.floor((now-Date.parse(start))/1000))} 秒</>
}
function Editor({s,index,project,solo,update,remove}:{s:Step;index:number;project:Project;solo:boolean;update:(v:Partial<Step>)=>void;remove:()=>void}){
 const files=project.execution?.resources.filter(r=>r.kind!=="access"&&(!r.lane||r.lane===s.lane)&&(!r.agent||r.agent===s.agent))||[];
 return <fieldset className="dc-step">
  <legend>任务 {index+1}</legend>
  <div className="dc-row">
   <input aria-label="任务标题" placeholder="任务标题" maxLength={160} required value={s.title} onChange={e=>update({title:e.target.value})}/>
   <button type="button" onClick={remove}>移除</button>
  </div>
  <div className="dc-options">
   <select aria-label="任务类型" value={s.lane} onChange={e=>{const lane=e.target.value as Lane;update({lane,mode:"",resources:[],agent:"external"})}}>
     {Object.entries(lanes).map(([k,v])=><option key={k} value={k}>{v}</option>)}
   </select>
  </div>
  <textarea aria-label="验收条件" placeholder="验收条件" rows={3} required maxLength={3000} value={s.criteria} onChange={e=>update({criteria:e.target.value})}/>
  <div className="dc-row">
   <details>
    <summary>已选 {s.resources.length} 个文件</summary>
    {!files.length&&<small>请先在项目配置中登记所需文件。</small>}
    {files.map(r=>{const k=r.kind+":"+r.path;return <label key={k}><input type="checkbox" checked={s.resources.includes(k)} onChange={e=>update({resources:e.target.checked?[...s.resources,k]:s.resources.filter(x=>x!==k)})}/>{r.path} · {r.write&&r.hash?"可修改":"只读"}</label>})}
   </details>
   {!solo&&<label><input type="checkbox" checked={s.claim} onChange={e=>update({claim:e.target.checked})}/>由我认领</label>}
  </div>
 </fieldset>
}

export function Dispatch({legacy,project,solo,me,tasks,api,reload,open,initial,planProject}:{
 legacy:boolean;project:Project;solo:boolean;me:string;tasks:Row[];api:<T>(path:string,body?:unknown)=>Promise<T>;reload:()=>Promise<void>;open:(id:string)=>void;initial:string;planProject?:(goal:string)=>void
}){
 const roots=tasks.filter(t=>t.id===t.dispatchId);
 const [selected,select]=useState(initial);
 const root=roots.find(t=>t.id===selected)||roots[0];
 const children=root?tasks.filter(t=>t.parent===root.id&&t.dispatchId===root.id).reverse():[];
 const done=children.filter(t=>t.status==="delivered").length;
 const mine=children.filter(t=>!t.inHandoff&&!t.remote&&t.status==="ready"&&t.owner===me&&t.agent!=="external");
 const [goal,setGoal]=useState(""),[plan,setPlan]=useState<Plan>();
 const [busy,wait]=useState(""),[error,fail]=useState(""),[note,setNote]=useState("");
 const [compose,show]=useState(!root);
 const command="node workspace-access.mjs "+(solo?"solo":"team")+" "+root?.id+" group";
 const [copied,copy]=useState("");
 async function send(action:string,body:Record<string,unknown>){
  if(busy)return;
  fail("");wait(action);
  try{
   const r=await api<any>(action==="claim"?"/api/action":"/api/dispatch",{action,projectId:project.id,...body});
   if(action==="plan"){setPlan(r);return}
   if(action==="publish"){select(r);setGoal("");setPlan(undefined);setNote("");show(false)}
   if(action==="summary")setNote("");
   await reload();
  }catch(e){fail((e as Error).message)}finally{wait("")}
 }
 function start(){
  if(!window.confirm("将启动 "+mine.length+" 项本人认领的任务，调用本机模型并可能消耗额度。项目执行会发送已授权文件正文。确认启动？"))return;
  send("start",{id:root.id,jobs:mine.map(t=>({id:t.id,kitUpdated:t.kitUpdated,version:t.versionCount}))});
 }
 function changeSteps(steps:Step[]){if(plan)setPlan({...plan,steps})}
 return <section className="dc" aria-labelledby="dispatch-title">
  <div className="dc-row dc-heading">
   <div><small>项目协作　/　{project.name}</small><h2 id="dispatch-title">调度中心</h2></div>
   {planProject&&<button type="button" disabled={!!busy} onClick={()=>planProject(goal)}>主 Agent 规划</button>}
   {root&&<button type="button" disabled={!!busy} onClick={()=>{show(!compose);fail("")}}>{compose?"查看执行进度":goal?"继续起草":"＋ 新目标"}</button>}
  </div>
  {compose||!root?<form className="dc-plan" onSubmit={e=>{e.preventDefault();if(plan)send("publish",{...plan,goal});else send("plan",{goal,planner:"local"})}}>
    <label htmlFor="dc-goal">交付目标</label>
    <textarea id="dc-goal" rows={3} maxLength={1600} disabled={!!busy||!!plan} placeholder="例如，完善成员权限管理，增加权限配置页面和接口，并补充验收文档。" required value={goal} onChange={e=>setGoal(e.target.value)}/>
    {!plan?<><div className="dc-row">
      <button className="primary" disabled={!!busy||!goal.trim()}>{busy?"正在拆分…":"拆分目标"}</button>
    </div><small>按目标推荐任务。 先预览分工，再确认发布。</small></>:<>
     <div className="dc-row"><h3>分工预览 · {plan.steps.length} 项</h3><button key="reset" type="button" disabled={!!busy} onClick={e=>{e.preventDefault();setPlan(undefined);fail("")}}>重新规划</button></div>
     <div className="dc-grid">{plan.steps.map((s,i)=><Editor key={i} s={s} project={project} solo={solo} index={i} remove={()=>changeSteps(plan.steps.filter((_,j)=>i!==j))} update={patch=>changeSteps(plan.steps.map((v,j)=>i===j?{...v,...patch}:v))}/>)}</div>
     <div className="dc-row"><button type="button" disabled={!!busy||plan.steps.length>=6} onClick={()=>changeSteps([...plan.steps,{...blank}])}>＋ 添加任务</button>
     <button className="primary" disabled={!!busy||!plan.steps.length}>{busy?"正在发布…":"确认发布分工"}</button></div>
     <small>汇总任务由你负责。{solo?"所有子任务自动认领。":"成员认领后即可复制提示词。"}</small>
    </>}
  </form>:<>
    <div className="dc-row dc-scope"><label>目标 <select aria-label="切换调度目标" disabled={!!busy} value={root.id} onChange={e=>{select(e.target.value);fail("");setNote("");copy("")}}>
    {roots.map(t=><option key={t.id} value={t.id}>{t.title.replace(/^交付汇总 · /,"")}</option>)}</select></label>
    <span aria-live="polite">{done} / {children.length} 已交付</span></div>
    <progress value={done} max={children.length||1} aria-label="交付进度"/>
    <div className="dc-jobs">
     {children.map(t=><article key={t.id}>
       <div><small>{lanes[t.lane]||"任务"}{t.owner&&" · "+t.owner}{t.remote&&" · 成员设备"}</small>
        <h3>{t.title}</h3>
        {(t.progress||t.tests)&&<small>{t.progress||t.tests}</small>}</div>
       <div className="dc-state" data-status={statusKey(t)}>{t.mergedAt?"已合入":t.status==="delivered"&&t.workMode==="develop"?"待合入":t.inHandoff?(t.syncRun?"设备接续中":"交接中"):status[t.status]}
        {t.startedAt&&<Timer start={t.startedAt}/>}{!!t.duration&&<small> · {(t.duration/1000).toFixed(1)} 秒</small>}</div>
       <div className="dc-row">{t.status==="open"&&<button disabled={!!busy} onClick={()=>send("claim",{id:t.id})}>认领</button>}
       <button type="button" onClick={()=>open(t.id)}>{t.status==="review"&&(t.remote?t.creator:t.owner)===me?"去验收":"任务详情"}</button></div>
     </article>)}
    </div>
    {children.some(t=>t.plannedMode&&t.owner&&!t.mergedAt)&&<details className="dc-grant"><summary>一条命令授权本组项目文件</summary>
      <p>在服务电脑的 Handoff 目录执行。逐项核对负责人及文件范围，确认后输入 read 或 develop。仅覆盖已认领的项目执行任务，有效期 24 小时。把 group 改为 revoke-group 可撤销。</p>
      <code>{command}</code> <button onClick={async()=>{try{await navigator.clipboard.writeText(command);copy("已复制")}catch{copy("请手动复制")}}}>{copied||"复制命令"}</button>
      <small>容器测试可在命令末尾加 go 或 node。请先核对第 05 章的镜像与依赖要求。</small>
    </details>}
    {legacy&&mine.length>0&&<div className="dc-row dc-actions"><small>只会启动本人已认领、等待执行的本机任务。</small><button className="primary" disabled={!!busy} onClick={start}>启动我的任务（{mine.length}）</button></div>}
    <div className="dc-report">
     <div className="dc-row"><h3>交付汇总 · {root.owner}</h3><button onClick={()=>open(root.id)}>{root.status==="review"?"查看汇总候选":root.status==="delivered"?"查看交付报告":"查看目标"}</button></div>
     <small>{root.status==="delivered"?"已验收归档。":done!==children.length?"子任务验收后自动同步摘要，全部交付后生成汇总。":"请核对文件合入状态和测试记录，报告由目标负责人最终验收。"}</small>
     {root.owner===me&&done===children.length&&root.status!=="delivered"&&<details><summary>补充联调记录</summary>
      <textarea aria-label="联调记录" value={note} onChange={e=>setNote(e.target.value)} maxLength={2000} placeholder="写明测试环境、结论及尚未验证的部分"/>
      <button disabled={!!busy||root.status==="review"&&!note.trim()} onClick={()=>send("summary",{id:root.id,note})}>重新汇总</button>
     </details>}
    </div>
  </>}
  {error&&<p role="alert">{error}</p>}
 </section>
}
