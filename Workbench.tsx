import {useEffect,useState} from "react";
import type {Project,Tab} from "./Projects";
import {ReadingView} from "./ReadingView";
import {Progress,QuickCopy} from "./FileHandoff";
import {ReceiptIcon,statusKey} from "./TaskStatus";
import {signalDesktop} from "./desktop";

function Blueprint(){
  return <svg className="pr-mark" viewBox="0 0 300 180" fill="none" aria-hidden="true">
    <g stroke="#bb8e71" strokeWidth=".8" strokeDasharray="3 4">
      <path d="M12 92 173 8M120 174 282 90M18 98 162 172M118 6 282 91M65 52v80M235 52v80M150 14v153"/>
    </g>
    {[2,1,0].map(i=><g key={i} transform={"translate(0,"+i*31+")"} stroke={i===0?"#ac4e27":"#89705d"} strokeLinejoin="round">
      <path fill={["#e8aa81","#ead9c4","#e3d4c1"][i]} d="M65 54l85 44 85-44v6l-85 44-85-44z"/>
      <path fill={["#fae6d5","#fffaf2","#f7ecdb"][i]} d="M65 54l85-44 85 44-85 44z"/>
      <path d="M150 98v6"/>
    </g>)}
    <g stroke="#ac4e27" strokeWidth="4.2"><path d="m114 50 43 22m-13-38 43 22m-50 6 30-16"/></g>
  </svg>
}
type Row={id:string;title:string;owner:string;creator:string;status:string;lane?:string;remote?:boolean;dispatchId?:string;workMode?:string;mergedAt?:string;inHandoff?:boolean;syncRun?:boolean;versionCount?:number;lastActivity?:string;approvedAt?:string;revision?:number};
type Lesson={task:string;title:string;text:string;tags:string;lane:string;version:number;revision:number;at:string;by:string;usedBy:string[]};
type Entry={task:string;at:string;version:number;device:string;progress:string;seq:number};
type Data={recent:Entry[];lessons:Lesson[]};
export type Pane="task"|"memory"|"record";
type Props={
 creatorReview:boolean;project:Project;tab:Tab;me:string;tasks:Row[];notice:React.ReactNode;
 api:<T>(path:string,body?:unknown)=>Promise<T>;change:(tab:Tab)=>void;
 open:(id:string,pane?:Pane)=>void;publish:()=>void;
};

function stamp(value?:string){
 return value?new Date(value).toLocaleString("zh-CN",{month:"numeric",day:"numeric",hour:"2-digit",minute:"2-digit",hour12:false}):"";
}
function direction(t:Row,me:string,creatorReview:boolean){
 const mine=t.owner===me,reviewer=(t.remote||creatorReview?t.creator:t.owner)===me;
 if(t.status==="review"&&reviewer)return {rank:0,label:"待我验收",action:"查看并验收",next:"核对候选成果与验收标准，决定通过或退回。"};
 if(t.status==="failed"&&mine)return {rank:1,label:"需要处理",action:"查看中断原因",next:"查看执行错误，确认如何恢复。"};
 if(t.status==="delivered"&&reviewer&&t.workMode==="develop"&&!t.mergedAt)return {rank:2,label:"待合入",action:"检查变更",next:"核对文件差异，确认后合入项目。"};
 if(t.status==="ready"&&mine){
  if(t.remote)return {rank:3,label:"成员设备任务",action:"查看任务",next:"在调度中心确认文件授权和设备状态。"};
  if(t.dispatchId===t.id&&!t.versionCount)return {rank:6,label:"等待汇总",action:"查看分工",next:"完成子任务验收后，系统会生成汇总候选。"};
  if(t.inHandoff)return {rank:3,label:t.syncRun?"设备接续中":"交接中",action:"继续工作",next:"查看最新工作进度，确认接手设备。"};
  return {rank:4,label:"已认领",action:"打开任务交接",next:"复制提示词交给 Agent。首次复制会创建本机任务目录。"};
 }
 if(mine&&["queued","running"].includes(t.status))return {rank:5,label:t.status==="queued"?"排队中":"执行中",action:"查看进度",next:"查看执行状态，等待候选成果。"};
 if(t.status==="open")return {rank:7,label:"待认领",action:"查看并认领",next:"阅读验收标准，确认后认领任务。"};
}
function excerpt(progress:string,section:string){
 const parts=progress.split(/^## (已完成|正在做|已尝试与决策|验证结果与阻塞|下一步)\s*$/m);
 const i=parts.indexOf(section);
 return i>0?parts[i+1]?.trim():"";
}
function Journal({entries,titles,open,compact=false}:{entries:Entry[];titles:Map<string,string>;open:Props["open"];compact?:boolean}){
 if(!entries.length)return <p className="wb-muted">还没有工作记录。Agent 保存进度后，你负责的任务会在这里显示检查点。</p>;
 return <ol className="wb-journal">{entries.map(entry=>{
 const headline=excerpt(entry.progress,"已完成")||excerpt(entry.progress,"正在做")||entry.progress.replace(/^## /gm,"").trim()||"保存了新的检查点";
 return <li key={entry.task+entry.at+entry.seq}>
  <small><time dateTime={entry.at}>{stamp(entry.at)}</time> · {entry.device} · 第 {entry.version} 版</small>
  <button className="wb-link" onClick={()=>open(entry.task,"record")}>{titles.get(entry.task)||"查看任务记录"} ↗</button>
  {compact?<div className="wb-clamp">{headline}</div>:<Progress value={entry.progress||headline}/>}
 </li>
 })}</ol>
}

export function Workbench({creatorReview,project:p,tab,me,tasks,api,change,open,notice,publish}:Props){
 const [data,setData]=useState<Data>(),[error,setError]=useState(""),[query,search]=useState("");
 const revision=tasks.reduce((n,t)=>Math.max(n,t.revision||0),0);
 useEffect(()=>{
  let alive=true,loading=false;
  async function load(){
   if(loading||document.hidden)return;
   loading=true;
   try{
    const result=await api<Data>("/api/workbench?project="+encodeURIComponent(p.id));
    if(alive){setData(result);setError("")}
   }catch(e){if(alive){setData(undefined);setError((e as Error).message)}}
   finally{loading=false}
  }
  load();
  const timer=setInterval(load,15000);
  document.addEventListener("visibilitychange",load);
  return ()=>{alive=false;clearInterval(timer);document.removeEventListener("visibilitychange",load)};
 },[p.id,me,revision,api]);
 useEffect(()=>{
  if(!data&&!error)return;
  let frame=requestAnimationFrame(()=>{frame=requestAnimationFrame(()=>signalDesktop("ready"))});
  return ()=>cancelAnimationFrame(frame);
 },[!!data,!!error]);
 const titles=new Map(tasks.map(t=>[t.id,t.title]));
 const recent=data?.recent||[],lessons=data?.lessons||[];
 const active=lessons.filter(l=>l.text);
 const message=error?<p role="alert">{error}</p>:!data?<p role="status">正在加载…</p>:null;
 if(tab==="library"){
  const match=query.trim().toLowerCase();
  const results=lessons.filter(l=>[l.text,l.tags,l.title,l.by].join(" ").toLowerCase().includes(match));
  return <article className="pr-page wb wb-library">
   <div className="pr-inline"><h2>记忆库</h2><input type="search" aria-label="搜索项目经验" placeholder="搜索经验、匹配词或来源" value={query} onChange={e=>search(e.target.value)}/></div>
   <p className="wb-muted">当前项目 · {active.length} 条有效经验。引用数来自任务当前的交接依据。</p>
   <section className="wb-paper"><h3>项目约定</h3><ReadingView text={p.memory||"项目负责人可在「项目管理 → 编辑规划」中填写项目记忆。"}/></section>
   {message||(!results.length&&<p className="wb-muted">{match?"没有匹配的经验。":"还没有已发布的经验。项目负责人可在已交付任务的「记忆」中提炼经验。"}</p>)}
   {results.map(l=><section className="wb-paper" key={l.task}>
    <div className="pr-inline"><h3>{l.title}</h3><small>{l.text?"已发布":"已停用"} · 修订 {l.revision}</small></div>
    {l.text&&<p className="wb-text">{l.text}</p>}
    <div className="wb-tags">
     <span>{{document:"研发评估文档",frontend:"前端",backend:"后端"}[l.lane]||"项目内所有类型"}</span>
     {l.tags&&<span>匹配词 · {l.tags}</span>}<span>当前引用 · {l.usedBy.length}</span>
    </div>
    <div className="pr-inline"><small>来源 · 第 {l.version} 版　{l.by} · {stamp(l.at)}</small>
    <button onClick={()=>open(l.task,"memory")}>{(p.manager||p.creator)===me?"管理经验":"查看交接依据"} →</button></div>
    {l.usedBy.length>0&&<details><summary>查看引用任务</summary>{l.usedBy.map(id=><button className="wb-link" key={id} onClick={()=>open(id,"memory")}>{titles.get(id)} ↗</button>)}</details>}
   </section>)}
  </article>
 }
 if(tab==="journal")return <article className="pr-page wb wb-library">
  <h2>我的工作记录</h2><p className="wb-muted">按时间展示你在本项目最近的 30 个文件检查点。打开任务可查看交付时间线。</p>
  <section className="wb-paper">{message||<Journal entries={recent} titles={titles} open={open}/>}</section>
 </article>;
 const pending=tasks.flatMap(t=>{
  const d=direction(t,me,creatorReview);
  if(!d)return [];
  const log=t.inHandoff?recent.find(e=>e.task===t.id&&e.version===(t.versionCount||0)+1):undefined;
  return [{t,...d,log,at:log?.at||t.lastActivity||""}];
 }).sort((a,b)=>a.rank-b.rank||b.at.localeCompare(a.at));
 const next=pending[0],delivered=tasks.filter(t=>t.status==="delivered").sort((a,b)=>(b.approvedAt||"").localeCompare(a.approvedAt||""));
 const quick=next&&next.t.status==="ready"&&!next.t.remote&&!next.t.syncRun&&next.t.dispatchId!==next.t.id;
 const done=delivered.length,review=tasks.filter(t=>t.status==="review").length;
 const complete=done>0&&done===tasks.length&&!delivered.some(t=>statusKey(t)==="merge");
 const percent=tasks.length?Math.floor(done*100/tasks.length):0;
 const last=delivered[0];
 const hasHistory=recent.length>0;
 return <article className="pr-page wb wb-home" aria-label={p.name}>
  <h2 className="hf-sr">{p.name}</h2>
  {notice}
  <div className="wb-grid">
   <section className="wb-focus">
    <Blueprint/>
    <div className="wb-kicker" data-hue={complete?"delivered":next?statusKey(next.t):undefined}>
     {complete?<svg width="17" height="17" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true"><circle cx="10" cy="10" r="8"/><path d="m6 10 3 3 5-6"/></svg>:<i/>}
     {next?next.label:complete?"交付完成":p.private?"私有项目":"项目概览"}
     <span>负责人 {p.manager||p.creator||"未指定"}</span>
     {next?.at&&<time>{next.log?next.log.device+" · ":""}{stamp(next.at)}</time>}
    </div>
    <h3>{next?.t.title||(complete?"全部任务已交付":tasks.length?"暂无待处理任务":"发布第一个任务")}</h3>
    {next?.log&&<p className="wb-clamp">上次进度　{excerpt(next.log.progress,"已完成")||excerpt(next.log.progress,"正在做")||"已保存检查点"}</p>}
    <p className="wb-clamp">{next?"下一步　"+(next.log&&excerpt(next.log.progress,"下一步")||next.next):complete?"最近交付于 "+stamp(last.approvedAt)+" · 共 "+done+" 项成果":tasks.length?"前往看板查看团队的工作进度。":"写下任务目标与验收标准，交给成员或 Agent 继续。"}</p>
    <div className="wb-actions">
     {quick&&<QuickCopy key={next.t.id} api={api} id={next.t.id} project={p.id} owner={me}/>}
     <button onClick={()=>next?open(next.t.id):complete?open(last.id):tasks.length?change("tasks"):publish()}>{quick?"查看任务":next?.action||(complete?"查看最新交付":tasks.length?"打开看板":"新建任务")}　→</button>
    </div>
   </section>
   <section className="wb-paper wb-counts">
    <div className="pr-inline"><h3>项目进度</h3><button onClick={()=>change("tasks")}>进入看板 →</button></div>
    <div className="wb-numbers"><div><b>{tasks.length-done-review}</b>未完成</div><div><b>{review}</b>待验收</div><div data-count={done}><b>{done}</b>已交付</div></div>
    <progress aria-label="已交付任务比例" value={done} max={tasks.length||1}/>
    <div className="wb-percent" data-complete={complete}><small>已交付 {done} / {tasks.length}</small><small>{percent}%</small></div>
    {pending.slice(1,3).map(x=><button className="pr-task" key={x.t.id} onClick={()=>open(x.t.id)}><span>{x.t.title}</span><small data-hue={statusKey(x.t)}>{x.label}</small></button>)}
   </section>
   {done>0&&<section className="wb-paper wb-delivered">
    <div className="pr-inline"><h3>最近交付</h3><button onClick={()=>change("tasks")}>全部任务 →</button></div>
    {delivered.slice(0,3).map(t=><button key={t.id} className="wb-result" data-hue={statusKey(t)} onClick={()=>open(t.id)}>
      <ReceiptIcon/>


      <span><strong>{t.title}</strong><small><em>{statusKey(t)==="merge"?"待合入":t.mergedAt?"已合入项目":"已验收"}</em>　·　{t.owner}　·　{stamp(t.approvedAt)}　·　第 {t.versionCount} 版</small></span>
      <span aria-hidden="true">›</span>
    </button>)}
   </section>}
   {(!done||hasHistory)&&<section className={"wb-paper"+(done?" wb-wide":"")}>
    <div className="pr-inline"><h3>最近工作</h3><button onClick={()=>change("journal")}>全部记录 →</button></div>
    {message||<Journal compact entries={recent.slice(0,3)} titles={titles} open={open}/>}
   </section>}
   <section className="wb-paper wb-knowledge">
    <div className="pr-inline"><h3>项目经验</h3><button onClick={()=>change("library")}>查看记忆库 →</button></div>
    {message||(active.length?active.slice(0,2).map(l=><div key={l.task} className="wb-lesson"><p className="wb-clamp">{l.text}</p><button className="wb-link" onClick={()=>open(l.task,"memory")}>{l.title} · 第 {l.version} 版 ↗</button></div>):<p className="wb-muted">在已交付任务的「记忆」中保存经验，后续任务可按内容匹配。</p>)}
   </section>
  </div>
  <section className="wb-paper wb-plan">
   <div className="pr-inline"><h3>项目目标与规划</h3><div className="pr-inline"><button onClick={()=>change("roadmap")}>查看发展路线 →</button><button onClick={()=>change("architecture")}>阅读总体架构 →</button></div></div>
   <ReadingView text={p.goal||"可在「项目管理 → 编辑规划」中说明项目目标。"}/>
   {p.now&&<><h4>阶段目标</h4><ReadingView text={p.now}/></>}
   {p.memory&&<><h4>项目约定</h4><ReadingView text={p.memory}/></>}
  </section>
 </article>
}
