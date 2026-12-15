import {useEffect,useMemo,useRef,useState} from "react";
import {sessionFetch} from "./session";
import {draftCriteria,planItems,suggestLane} from "./RoadmapPlan";
import type {Lane} from "./PromptComposer";
import {phases,type Phase,type Project} from "./Projects";

export type TaskFields={title:string;criteria:string;lane:Lane;phase:Phase};
type Engine="codex"|"claude"|"api"|"local";
const labels={local:"本地整理",codex:"Codex",claude:"Claude Code",api:"模型 API"};

function localDraft(input:string,prior:TaskFields):TaskFields{
 const goal=input.replace(/^(请|麻烦)?(帮我|给我)?(创建|发布|新建)?(一个)?任务[：:，,\s]+/,"").trim()||input;
 const phase=/下一阶段|下阶段/.test(goal)?"next":/长期方向|长期规划/.test(goal)?"later":prior.phase;
 const lane=/前端|后端|文档|评估|调研/.test(goal)||!prior.title?suggestLane(goal):prior.lane;
 const subject=goal.split(/[。！？，；\n]/)[0].replace(/^(请|麻烦)?(帮我|给我)/,"").trim()||goal;
 const title=prior.title||Array.from(subject).slice(0,48).join("");
 if(prior.criteria)return {title,lane,phase,criteria:prior.criteria+"\n\n补充要求\n"+goal};
 let criteria=draftCriteria(goal,lane);
 if(/修复|故障|报错|异常|失败|bug/i.test(goal))criteria+="\n- 给出可复现问题的步骤，对比修复前后的表现。";
 if(/权限|授权|撤权|越权/.test(goal))criteria+="\n- 分别用有权限和无权限的账号验证操作结果。";
 if(/跨设备|换设备|断线|断网/.test(goal))criteria+="\n- 在两端核对最后保存的状态，并验证连接中断后如何恢复。";
 return {title,lane,phase,criteria};
}

export function TaskAssistant({project,current,apply,children,locked,duplicates,sessionUser,text,write,source,close}:{
 source?:string;close:()=>void;
 sessionUser:string;text:string;write:(value:string)=>void;
 project:Project;current:TaskFields;apply:(v:TaskFields,restore?:boolean)=>void;
 children:React.ReactNode;locked:boolean;duplicates:string[];
}){
 const [engines,options]=useState<Engine[]>([]);
 const [engine,pick]=useState<Engine>("local");
 const [open,show]=useState(false);
 const toggle=useRef<HTMLButtonElement>(null);
 const preference=JSON.stringify(["handoff-draft-engine",sessionUser,project.id]);
 const [context,include]=useState(false);
 const [last,save]=useState<{fields:TaskFields;result:TaskFields;input:string;engine:Engine}>();
 const [error,fail]=useState("");
 const [pending,wait]=useState(false);
 const textarea=useRef<HTMLTextAreaElement>(null);
 const flight=useRef<AbortController|undefined>(undefined);
 const revision=useRef(project.revision);
 revision.current=project.revision;
 const hasDraft=!!(current.title||current.criteria);
 const plan=project[current.phase];
 const suggestions=useMemo(()=>open?planItems(plan):[],[plan,open]).filter(x=>!duplicates.includes(x)&&x.length<110).slice(0,2);
 useEffect(()=>{
  if(!project.id||!open)return;
  textarea.current?.focus();
  const controller=new AbortController();
  const dialog=textarea.current?.closest("dialog");
  const cancel=()=>{flight.current?.abort();flight.current=undefined;wait(false);show(false)};
  dialog?.addEventListener("close",cancel);
  sessionFetch("/api/task-draft",{method:"POST",headers:{"Content-Type":"application/json"},signal:controller.signal,
   body:JSON.stringify({projectID:project.id,engine:"options"})})
   .then(async r=>{if(!r.ok||controller.signal.aborted)return;const engines:Engine[]=(await r.json())||[];
    let preferred:Engine|undefined;
    try{preferred=sessionStorage.getItem(preference) as Engine}catch{}
    if(!controller.signal.aborted){options(engines);pick(preferred&&(preferred==="local"||engines.includes(preferred))?preferred:engines[0]||"local")}
   }).catch(()=>{});
  return ()=>{controller.abort();flight.current?.abort();dialog?.removeEventListener("close",cancel)};
 },[preference,open]);
 async function generate(use:Engine=engine){
  const input=text.trim();
  if(!input||flight.current||locked)return;
  fail("");
  const controller=new AbortController();
  flight.current=controller;wait(true);
  try{
   let draft:TaskFields;
   if(use==="local")draft=localDraft(input,current);
   else{
    const r=await sessionFetch("/api/task-draft",{method:"POST",signal:controller.signal,headers:{"Content-Type":"application/json"},
     body:JSON.stringify({projectID:project.id,revision:project.revision,engine:use,instruction:input,draft:current,context})});
    const data=await r.json();
    if(!r.ok)throw Error(data.error||"未生成草稿");
    draft=data;
   }
   if(controller.signal.aborted)return;
   if(revision.current!==project.revision)throw Error("项目规划已更新，请核对后再生成。");
   save({fields:current,result:draft,input,engine:use});apply(draft);show(false);write("");toggle.current?.focus();
  }catch(e){if(!controller.signal.aborted)fail((e as Error).message||"生成失败，请重试")}
  finally{if(flight.current===controller){flight.current=undefined;wait(false)}}
 }
 return <>
  <div className="draft-bar">
   <h2 id="new-title">发布新任务</h2>
   <button ref={toggle} type="button" className="draft-toggle" disabled={locked||pending} aria-expanded={open} aria-controls="draft-helper" onClick={()=>{show(!open);fail("")}}>
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinejoin="round" aria-hidden="true">
     <path d="M10 4c1 6 2 7 8 8-6 1-7 2-8 8-1-6-2-7-8-8 6-1 7-2 8-8Z"/><path d="M19 1v7M15.5 4.5h7M19 16v6m-3-3h6"/>
    </svg>发布助手
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.4" aria-hidden="true"><path d="m2 4 4 4 4-4"/></svg>
   </button>
   <button type="button" className="draft-close" aria-label="关闭" title="关闭" onClick={close}>
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true"><path d="M5 5l10 10M15 5 5 15"/></svg>
   </button>
  </div>
  <p className="publish-project">所属项目 · {project.name}{source}</p>
  {open&&<section id="draft-helper" className="draft-helper" aria-label="发布助手">
   <div className="draft-head">
    <strong>{hasDraft?"想怎样调整这份草稿？":"想让助手帮你起草什么？"}</strong>
    <select aria-label="起草方式" value={engine} disabled={pending||locked} onChange={e=>{pick(e.target.value as Engine);fail("");try{sessionStorage.setItem(preference,e.target.value)}catch{}}}>
     {[...engines,"local" as const].map(id=><option key={id} value={id}>{labels[id]}</option>)}
    </select>
   </div>
   <textarea ref={textarea} aria-label="告诉助手你的需求" disabled={pending||locked} rows={3} maxLength={3000}
    placeholder={hasDraft?"继续补充，例如「再加一条断网后的验收标准」":"你想完成什么？例如「给任务看板加搜索，能按标题和负责人查找」"}
    value={text} onChange={e=>{write(e.target.value);fail("")}}
    onKeyDown={e=>{if((e.ctrlKey||e.metaKey)&&e.key==="Enter"){e.preventDefault();generate()}}}/>
   {!hasDraft&&!text&&suggestions.length>0&&<div className="draft-examples"><small>从{phases[current.phase]}开始</small>
    {suggestions.map(line=><button key={line} type="button" title={line} onClick={()=>{write(line);textarea.current?.focus()}}>{line}</button>)}
   </div>}
   {engine!=="local"?<>
    <label className="draft-context"><input type="checkbox" checked={context} disabled={pending} onChange={e=>include(e.target.checked)}/>参考项目目标、规划、记忆和相关经验摘要</label>
    <small>生成时将需求和当前草稿{context?"及勾选的摘要":""}发送给 {labels[engine]}，可能使用模型额度。</small>
   </>:<small>使用本机规则整理范围和验收项，不调用模型。补充内容会追加到草稿。</small>}
   {error&&<p role="alert">{error}</p>}
   <div className="draft-buttons">
    {text&&!pending?<button type="button" className="draft-link" onClick={()=>{write("");fail("")}}>清空补充</button>:null}
    {error&&engine!=="local"&&<button type="button" onClick={()=>generate("local")}>改用本地整理</button>}
    {pending?<><span role="status">正在起草…</span><button type="button" onClick={()=>flight.current?.abort()}>取消</button></>:
     <button type="button" className="primary" disabled={!text.trim()||locked} onClick={()=>generate()}>{hasDraft?"更新草稿":"生成草稿"}</button>}
   </div>
  </section>}
  {last&&!open&&<div className="draft-review" role="status">
   <span>{labels[last.engine]} 已起草 · {phases[current.phase]}</span>
   <button type="button" className="draft-link" disabled={locked} onClick={()=>{
    if((last.result.title!==current.title||last.result.criteria!==current.criteria||last.result.phase!==current.phase||last.result.lane!==current.lane)&&!confirm("撤销生成也会替换之后手动修改的内容，确定撤销？"))return;
    apply(last.fields,true);write(last.input);show(true);save(undefined);fail("");
   }}>撤销上次生成</button>
  </div>}
  <fieldset className="draft-review-fields" disabled={pending||locked}>
   {children}
   <div className="draft-submit">
    {text.trim()&&!pending&&<small>{open?"请先更新草稿，或收起助手直接发布当前表单。":"助手中未应用的补充不会发布。"}</small>}
    <button type="submit" className="primary" disabled={open&&!!text.trim()||!current.title.trim()||!current.criteria.trim()}>发布</button>
   </div>
  </fieldset>
 </>
}
