import {useEffect,useRef,useState} from "react";
import {phases,type Phase,type Project} from "./Projects";
import {Diff} from "./VersionDiff";
import {sessionFetch} from "./session";

export type RoadmapMode=Phase|"all"|"analyze";
type Item={title:string;phase:Phase;status:string};
type Evidence={counts:Record<string,number>;pending:Item[];delivered:Item[]};
type Preview={base:string;prompt:string;engines:string[]|null;evidence:Evidence};
type Edit={phase:Phase;content:string;reason:string};
const labels:Record<string,string>={local:"本地整理（不调用模型）",external:"外部 Agent · 复制提示词",codex:"Codex",claude:"Claude Code",api:"模型 API"};
const actions:Record<string,string>={review:"验收",merge:"核对变更并合入",failed:"排查失败原因并复测",open:"确认负责人并推进",running:"核对执行结果",queued:"跟进排队任务",ready:"跟进交付"};
const stages:Phase[]=["now","next","later"];

// A deterministic fallback for installations without a configured model.
function organize(p:Project,e:Evidence):Edit[]{
 const out:Edit[]=[];
 for(const phase of stages){
  const todo=e.pending.filter(t=>t.phase===phase&&!p[phase].includes(t.title)).slice(0,4);
  const lines=todo.map(t=>"- "+(actions[t.status]||"推进")+"「"+t.title.replace(/\s+/g," ")+"」");
  if(lines.length)out.push({phase,content:[p[phase],lines.join("\n")].filter(Boolean).join("\n\n"),reason:"将近期尚未完成的 "+lines.length+" 项工作补入"+phases[phase]+"，保留原计划。"});
 }
 if(!out.length&&e.delivered.length&&!e.pending.length){
  const last=e.delivered[0].title.replace(/\s+/g," ");
  const line="- 复盘「"+last+"」的验收结果，确认下一阶段的改进项和验收标准。";
  if(!p.next.includes(line))out.push({phase:"next",content:[p.next,line].filter(Boolean).join("\n\n"),reason:"当前没有未完成任务，可从最近一次交付提炼改进项。"});
 }
 return out;
}

export function RoadmapEditor({project,mode,close,save}:{project:Project;mode:RoadmapMode;close:()=>void;save:(p:Project)=>Promise<void>}){
 const [base]=useState(project);
 const assist=mode==="analyze";
 const [preview,setPreview]=useState<Preview>();
 const [engine,setEngine]=useState("local");
 const [raw,setRaw]=useState("");
 const [copied,setCopied]=useState(false);
 const [edits,setEdits]=useState<Edit[]>(()=>assist?[]:stages.filter(k=>mode==="all"||mode===k).map(phase=>({phase,content:base[phase],reason:""})));
 const [selected,setSelected]=useState<Phase[]>([]);
 const [review,setReview]=useState(false);
 const [busy,setBusy]=useState("");
 const [error,setError]=useState("");
 const ref=useRef<HTMLDialogElement>(null);
 const flight=useRef<AbortController|undefined>(undefined);
 const stale=base.revision!==project.revision;
 const changed=edits.filter(x=>x.content.trim()!==base[x.phase]&&(!assist||selected.includes(x.phase)));
 const invalid=changed.some(x=>Array.from(x.content.trim()).length>8000||(assist&&!x.content.trim()));
 async function request<T>(engine:string,signal:AbortSignal):Promise<T>{
  const response=await sessionFetch("/api/roadmap-draft",{method:"POST",headers:{"Content-Type":"application/json"},signal,
   body:JSON.stringify({projectID:base.id,revision:base.revision,engine,base:preview?.base,reply:engine==="external"?raw:undefined})});
  const result=await response.json();
  if(!response.ok)throw Error(result.error||"无法分析路线");
  return result;
 }
 useEffect(()=>{
  ref.current?.showModal();
  if(!assist)return;
  const controller=new AbortController();
  request<Preview>("preview",controller.signal).then(data=>{
   if(controller.signal.aborted)return;
   setPreview(data);
   setEngine(data.engines?.[0]||"local");
  }).catch(e=>{if(!controller.signal.aborted)setError(e.message)});
  return ()=>{controller.abort();flight.current?.abort()};
 },[]);
 function dismiss(){
  if(busy==="保存中…")return;
  if((changed.length||raw.trim())&&!window.confirm("放弃本次未保存的路线内容？"))return;
  flight.current?.abort();close();
 }
 async function analyze(){
  if(!preview||busy||flight.current)return;
  const ctrl=new AbortController();
  flight.current=ctrl;setBusy("正在分析…");setError("");
  try{
   const changes=engine==="local"?organize(base,preview.evidence):(await request<{changes:Edit[]}>(engine,ctrl.signal)).changes;
   if(ctrl.signal.aborted)return;
   const proposed=changes.filter(c=>c.content.trim()!==base[c.phase]);
   setEdits(proposed);setSelected([]);setReview(true);ref.current?.scrollTo(0,0);
  }catch(e){if(!ctrl.signal.aborted)setError((e as Error).message)}
  finally{flight.current=undefined;setBusy("")}
 }
 async function submit(){
  if(!changed.length||busy||stale||invalid)return;
  setBusy("保存中…");setError("");
  const next={...base};
  for(const edit of changed)next[edit.phase]=edit.content.trim();
  try{await save(next)}catch(e){setError((e as Error).message);setBusy("")}
 }
 const evidence=preview?.evidence;
 const counts=evidence?.counts||{};
 const count=Object.values(counts).reduce((n,v)=>n+v,0);
 const title=assist?review?"审阅路线建议":"Agent 分析建议":mode==="all"?"编辑路线":"编辑"+phases[mode];
 return <dialog className="pc-panel route-panel" ref={ref} aria-label={title} onCancel={e=>{e.preventDefault();dismiss()}}>
  <header><div className="pr-inline"><small>{base.name}　/　v{base.revision}</small>
   <button onClick={dismiss} disabled={busy==="保存中…"}>关闭</button></div><h2>{title}</h2>
   {stale&&<p role="alert">规划已更新至 v{project.revision}。请复制未保存的文字，关闭后重新打开。</p>}
  </header>
  <fieldset disabled={!!busy}>
   {assist&&!review?(!preview?(!error&&<p role="status">正在读取项目进度…</p>):<>
    <div className="route-basis">
     <strong>项目进度</strong><span>共 {count} 项　已交付 {counts.delivered||0} 项　待处理 {count-(counts.delivered||0)} 项</span>
     <small>分析包含项目目标、三阶段规划和状态统计，附最近 {evidence!.delivered.length} 项已交付与 {evidence!.pending.length} 项待处理任务的标题和阶段。待合入计入待处理。</small>
     <details><summary>查看完整提示词与分析依据</summary><pre>{preview.prompt}</pre></details>
    </div>
    <label>分析方式<select value={engine} onChange={e=>{setEngine(e.target.value);setError("");setCopied(false)}}>
     {[...(preview.engines||[]),"external","local"].map(x=><option key={x} value={x}>{labels[x]}</option>)}
    </select></label>
    {engine==="external"?<>
     <button type="button" onClick={async()=>{try{await navigator.clipboard.writeText(preview.prompt);setCopied(true);setError("")}catch{setError("请展开分析依据，手动复制提示词。")}}}>{copied?"已复制提示词":"复制分析提示词"}</button>
     <label>粘贴 Agent 返回的 JSON<textarea rows={6} value={raw} onChange={e=>setRaw(e.target.value)} placeholder="将提示词交给受信任的 Agent，在这里粘贴完整回复。"/></label>
    </>:<small>{engine==="local"?"按任务状态补充待办，全部完成时给出复盘建议。只使用本地规则。":"点击生成后，工作台服务端将以上资料发送给所选模型，可能消耗额度。请先检查敏感内容。"}</small>}
    <div className="pc-actions"><button className="primary" disabled={stale||engine==="external"&&!raw.trim()} onClick={analyze}>{busy||(engine==="external"?"预览建议":"生成建议")}</button></div>
   </>):<>
    {assist&&<><button onClick={()=>{if(!changed.length||window.confirm("放弃选中的调整并重新分析？")){setEdits([]);setReview(false);setError("")}}}>← 重新分析</button>
     <p>{labels[engine]} · {edits.length?"勾选要采纳的阶段，可在保存前修改正文。":"没有产生新的调整建议，现有路线保持不变。"}</p></>}
    {!!edits.length&&<small>支持 Markdown，每阶段最多 8000 字。改写已有条目可能影响其任务关联显示，原任务和交付记录会保留。</small>}
    {edits.map((edit,i)=><section key={edit.phase} className="route-field">
     {assist&&<><label className="route-choice"><input type="checkbox" checked={selected.includes(edit.phase)} onChange={e=>setSelected(e.target.checked?[...selected,edit.phase]:selected.filter(k=>k!==edit.phase))}/>采纳{phases[edit.phase]}</label>
     <p>{edit.reason}</p></>}
     <label>{phases[edit.phase]}<textarea aria-label={phases[edit.phase]} rows={edits.length===1?9:5} value={edit.content} placeholder="填写阶段目标、交付内容和验收条件" onChange={e=>setEdits(edits.map((x,j)=>j===i?{...x,content:e.target.value}:x))}/></label>
     {edit.content.trim()!==base[edit.phase]&&<details open={assist}><summary>对比原文</summary><Diff before={base[edit.phase]} after={edit.content.trim()}/></details>}
    </section>)}
    {invalid&&<p role="alert">请检查选中阶段的内容是否为空或超过 8000 字。</p>}
    {!!edits.length&&<div className="pc-actions route-save"><small>将更新 {changed.length} 个阶段</small>
     <button className="primary" onClick={submit} disabled={!changed.length||stale||invalid}>{busy||(assist?"确认采纳并保存":"保存路线")}</button></div>}
   </>}
   {error&&<p role="alert">{error}</p>}
  </fieldset>
 </dialog>
}
