import {useEffect, useRef, useState} from "react";
import {ReadingView} from "./ReadingView";
import {ConfigPanel,type Profile} from "./Execution";
import {GitPanel} from "./GitPanel";
import {PlannerChoice} from "./Planning";
import {desktop} from "./desktop";
import {Discovery,emptyProfile,mergeProfile} from "./Discovery";
import {RoadmapEditor,type RoadmapMode} from "./RoadmapEditor";
import {RoadmapPlan,type RoadmapDraft} from "./RoadmapPlan";

export const phases = {now:"当前重点",next:"下一阶段",later:"长期方向"};
export type Phase = keyof typeof phases;
export type Project = Record<Phase,string> & {
  private?:boolean;members?:string[];id:string; name:string; goal:string; architecture:string;memory:string;
  manager?:string;pending?:Record<string,number>;
  execution?:Profile;
  revision:number; creator:string; editor:string; updatedAt:string;
};
export const emptyProject:Project={id:"",name:"",goal:"",architecture:"",memory:"",now:"",next:"",later:"",revision:0,creator:"",editor:"",updatedAt:""};
const tabs={overview:"项目概览",tasks:"任务看板",library:"记忆库",journal:"工作记录",dispatch:"调度中心",members:"成员与设备",architecture:"总体架构",roadmap:"发展路线"};
export type Tab=keyof typeof tabs;
const entries=Object.entries(phases) as [Phase,string][];

function useProjectMenu(){
  const [managing,setManaging]=useState(false);
  const tools=useRef<HTMLDivElement>(null);
  const trigger=useRef<HTMLButtonElement>(null);
  useEffect(()=>{
    if(!managing)return;
    function outside(event:Event){
      if(!tools.current?.contains(event.target as Node))setManaging(false);
    }
    function escape(event:KeyboardEvent){
      if(event.key==="Escape"){setManaging(false);trigger.current?.focus()}
    }
    document.addEventListener("pointerdown",outside);
    document.addEventListener("focusin",outside);
    document.addEventListener("keydown",escape);
    return ()=>{
      document.removeEventListener("pointerdown",outside);
      document.removeEventListener("focusin",outside);
      document.removeEventListener("keydown",escape);
    };
  },[managing]);
  function choose(action:()=>void){
    setManaging(false);
    trigger.current?.focus();
    action();
  }
  function navigate(e:React.KeyboardEvent){
    if(!["ArrowDown","ArrowUp","Home","End"].includes(e.key))return;
    e.preventDefault();
    setManaging(true);
    const origin=e.target;
    const key=e.key;
    requestAnimationFrame(()=>{
      const items=Array.from(tools.current?.querySelectorAll<HTMLButtonElement>("[data-options] button")||[]).filter(b=>b.offsetWidth>0);
      if(!items.length)return;
      const index=items.findIndex(b=>b===origin);
      const selected=items.findIndex(b=>b.getAttribute("aria-selected")==="true");
      const next=key==="Home"?0:key==="End"?items.length-1:
        index===-1&&selected>=0?selected:
        key==="ArrowDown"?(index+1)%items.length:index<=0?items.length-1:index-1;
      items[next].focus();
    });
  }
  return {managing,setManaging,tools,trigger,choose,navigate};
}

const menuPaths={
  architecture:"M9 3h6v5H9zM3 16h6v5H3zM15 16h6v5h-6zM12 8v4M6 16v-4h12v4",
  roadmap:"M5 16V3m0 1h13l-3 4 3 4H5M5 16v5",
  config:"M3 7h4m4 0h10M3 17h10m4 0h4M11 7a2 2 0 1 1-4 0 2 2 0 1 1 4 0M17 17a2 2 0 1 1-4 0 2 2 0 1 1 4 0",
  edit:"M14 5l5 5M4 20l1-5L17 3a1.4 1.4 0 0 1 2 0l2 2a1.4 1.4 0 0 1 0 2L9 19z",
  changes:"M5 4h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H9l-5 3v-3a2 2 0 0 1-1-2V6a2 2 0 0 1 2-2M7 9h10M7 13h6",
  history:"M3 4v5h5M3 9a9 9 0 1 1 .5 7M12 7v5l3 2",
  git:"M6 7v10m12-10c0 7-12 4-12 10M8 5a2 2 0 1 1-4 0 2 2 0 1 1 4 0M8 19a2 2 0 1 1-4 0 2 2 0 1 1 4 0M20 5a2 2 0 1 1-4 0 2 2 0 1 1 4 0",
  add:"M12 4v16M4 12h16",check:"m4 12 5 5L20 6",chevron:"m5 9 7 7 7-7",
  lock:"M6 10h12v10H6zM8 10V7a4 4 0 0 1 8 0v3"
};
function ProjectIcon({name}:{name:keyof typeof menuPaths}){
  return <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={menuPaths[name]}/></svg>
}

export function ProjectPicker({projects,current,disabled,change}:{projects:Project[];current:Project;disabled:boolean;change:(id:string)=>void}){
  const {managing:open,setManaging,tools,trigger,choose,navigate}=useProjectMenu();
  useEffect(()=>{
    if(open)tools.current?.querySelector<HTMLButtonElement>('[aria-selected="true"]')?.focus();
  },[open]);
  useEffect(()=>{setManaging(false)},[current.id,disabled]);
  return <div className="project-switch" ref={tools} onKeyDown={navigate}>
    <h1 className="hf-title">
      <button className="pr-picker" ref={trigger} title={current.name} aria-label="切换项目" aria-haspopup="listbox" aria-expanded={open} aria-controls="project-options"
       disabled={disabled||!projects.length} value={current.id} onClick={()=>setManaging(!open)}>
       <span>{current.name||"加载中…"}</span>{current.private&&<ProjectIcon name="lock"/>}<ProjectIcon name="chevron"/>
      </button>
    </h1>
    {open&&<div className="project-options">
      <div className="project-caption">切换项目<span>{projects.length}</span></div>
      <div id="project-options" role="listbox" aria-label="项目列表" data-options>
       {projects.map(p=><button key={p.id} role="option" aria-label={p.name+(p.private?" · 私有":"")} aria-selected={p.id===current.id}
         tabIndex={p.id===current.id?0:-1} value={p.id} onClick={()=>choose(()=>{if(p.id!==current.id)change(p.id)})}>
         <span className="project-initial" aria-hidden="true">{Array.from(p.name)[0]?.toUpperCase()}</span>
         <span className="project-name" title={p.name}>{p.name}</span>
         {p.private&&<span className="project-private"><ProjectIcon name="lock"/>私有</span>}
         {p.id===current.id&&<ProjectIcon name="check"/>}
       </button>)}
      </div>
    </div>}
  </div>
}

export function ProjectTabs({tab,change,project,me,save,solo,review,configure,plan}:{
  configure:(profile:Profile,uploads:Record<string,string>,architecture?:string,revision?:number)=>Promise<void>;
  review:(page:"history"|"list")=>void;
  solo:boolean;tab:Tab;change:(tab:Tab)=>void;project:Project;me:string;plan:()=>void;save:(p:Project,ticket?:string,planner?:string)=>Promise<void>
}){
  const [draft,setDraft]=useState(emptyProject);
  const [planner,selectPlanner]=useState("");
  const suggestedArch=useRef("");
  const [ticket,setTicket]=useState(""),[scanning,setScanning]=useState(false);
  const [session,nextSession]=useState(0);
  const [saving,setSaving]=useState(false);
  const [error,setError]=useState("");
  const modal=useRef<HTMLDialogElement>(null);
  function start(value:Project){
    selectPlanner("");suggestedArch.current="";nextSession(n=>n+1);setDraft(value);setTicket("");setScanning(false);setError("");
    modal.current?.showModal();
    modal.current?.scrollTo(0,0);
  }
  const fields:[keyof Pick<Project,"goal"|"architecture"|"memory"|Phase>,string,string,number][]=[
    ["goal","项目目标","为谁解决什么问题？如何判断交付成功？",3],
    ["architecture","总体架构","记录模块职责、数据流、接口边界和关键决策。",7],
    ["memory","项目记忆","经确认的团队约定，会加入后续任务的交接依据。",3],
    ...entries.map(([key,label])=>[key,label,"填写阶段目标、交付内容和验收条件。",3] as [Phase,string,string,number])
  ];
  const manager=(project.manager||project.creator)===me;
  const pages=Object.entries(tabs).filter(([k])=>!solo||k!=="members");
  const [configuring,setConfiguring]=useState(false);
  const [git,setGit]=useState(false);
  const {managing,setManaging,tools,trigger,choose,navigate}=useProjectMenu();
  return <div className="pr-nav">
    <nav aria-label="项目页面">
      {pages.filter(([key])=>key!=="architecture"&&key!=="roadmap").map(([key,name])=><button key={key} aria-current={key===tab?"page":undefined} onClick={()=>change(key as Tab)}>{name}</button>)}
      <select aria-label="其他项目页面" value={tab==="tasks"||tab==="overview"?"":tab} onChange={e=>change(e.target.value as Tab)}>
        <option value="" disabled>更多页面</option>
        {pages.slice(2).map(([key,name])=><option key={key} value={key}>{name}</option>)}
      </select>
    </nav>
    <button className="git-launch" aria-label="Git 代码管理" onClick={()=>setGit(true)}>
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
       <circle cx="6" cy="5" r="2.5"/><circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="5" r="2.5"/><path d="M6 7.5v9m12-9c0 8-12 3-12 9"/>
      </svg>Git
    </button>
    <div className="pr-tools" ref={tools} onKeyDown={navigate}>
      <button ref={trigger} aria-label="项目管理" aria-expanded={managing} aria-controls="pr-actions" onClick={()=>setManaging(!managing)}>{tab==="architecture"||tab==="roadmap"?tabs[tab]:"项目管理"}</button>
      <div id="pr-actions" data-options hidden={!managing}>
        <button className="git-mobile" onClick={()=>choose(()=>setGit(true))}><ProjectIcon name="git"/>Git 代码管理</button>
        <button onClick={()=>choose(()=>change("architecture"))}><ProjectIcon name="architecture"/>总体架构</button>
        <button onClick={()=>choose(()=>change("roadmap"))}><ProjectIcon name="roadmap"/>发展路线</button>
        <hr/>
        {project.execution&&<button onClick={()=>choose(()=>setConfiguring(true))}><ProjectIcon name="config"/>项目配置</button>}
        {project.id&&manager&&<button onClick={()=>choose(plan)}><ProjectIcon name="roadmap"/>主 Agent 规划</button>}
        {project.id&&manager&&<button onClick={()=>choose(()=>start(project))}><ProjectIcon name="edit"/>编辑规划</button>}
        {project.id&&<><button onClick={()=>choose(()=>review("list"))}><ProjectIcon name="changes"/>变更提议</button><button onClick={()=>choose(()=>review("history"))}><ProjectIcon name="history"/>版本历史</button></>}
        <hr/>
        <button aria-label="＋ 新建项目" onClick={()=>choose(()=>start(emptyProject))}><ProjectIcon name="add"/>新建项目</button>
      </div>
    </div>
    {configuring&&project.execution&&<ConfigPanel profile={project.execution} project={project} name={project.name} manager={manager} save={configure} close={()=>setConfiguring(false)}/>}
    {git&&<GitPanel key={project.id} project={project} close={()=>setGit(false)} bind={manager&&project.execution?repo=>configure({...project.execution!,repo},{}):undefined}/>}
    <dialog className="pr-editor" ref={modal} aria-labelledby="pr-name" onCancel={e=>{if(saving||scanning)e.preventDefault()}}>
      <form onSubmit={async e=>{
        e.preventDefault();if(scanning||saving)return;setSaving(true);setError("");
        try{await save(draft,ticket,planner);modal.current?.close()}
        catch(ex){setError((ex as Error).message)}
        finally{setSaving(false)}
      }}>
        <div className="pr-inline"><h2 id="pr-name">{draft.id?"编辑规划":"新建项目"}</h2>
          <button type="button" disabled={saving||scanning} onClick={()=>modal.current?.close()}>取消</button></div>
        {draft.id&&<p>认领或刷新时会按任务下发项目资料。支持 Markdown，请勿填写密钥。</p>}
        <label>项目名称<input required maxLength={60} value={draft.name} onChange={e=>setDraft({...draft,name:e.target.value})}/></label>
        {!draft.id&&<Discovery key={"scan-"+session} onBusy={setScanning} disabled={saving} onTicket={next=>{
          const previous=suggestedArch.current;
          if(ticket)setDraft(old=>({...old,execution:undefined,architecture:previous===old.architecture?"":old.architecture}));
          suggestedArch.current="";
          setTicket(next);
        }} architecture={draft.architecture} apply={(f,include)=>{suggestedArch.current=include?f.architecture:"";setDraft({...draft,name:draft.name||f.name.slice(0,60),execution:mergeProfile(draft.execution||emptyProfile(),f.profile),architecture:include?f.architecture:draft.architecture})}}/>}
        {!draft.id&&draft.execution&&<p className="scan-status">{draft.execution.stack} · 已选 {draft.execution.resources.length} 个路径，创建后可在项目配置调整。</p>}
        {!draft.id&&<PlannerChoice value={planner} change={selectPlanner}/>}
        {planner&&<><label>项目目标<textarea rows={3} maxLength={8000} value={draft.goal} onChange={e=>setDraft({...draft,goal:e.target.value})} placeholder="为谁解决什么问题，如何验收？"/></label>
         <small>创建后先预览规划依据。未经确认不会调用模型或发布任务。</small></>}
        {!draft.id&&!solo&&<small>{draft.private?"私有项目":"默认工作区共享，可在高级设置中设为私有。"}</small>}
        <details key={"options-"+session} open={!!draft.id} className="simple-options">
        <summary>{draft.id?"规划与成员":"高级设置"}</summary>
        {!desktop&&!draft.id&&<label>本机工作目录（选填）<input placeholder="浏览器不提供完整路径，按需填写" value={draft.execution?.root||""} onChange={e=>setDraft({...draft,execution:{...(draft.execution||emptyProfile()),root:e.target.value}})}/></label>}
        {!solo && draft.id!=="default" && <div className="pr-access">
          <label><input type="checkbox" checked={!!draft.private} disabled={!!draft.id&&project.private} onChange={e=>setDraft({...draft,private:e.target.checked})}/>私有项目</label>
          {draft.private?<><p>创建人自动加入。仅下列已注册成员和创建人可访问。保存为私有后不能直接改回共享。缩小范围会撤销本项目的外部凭证，既有文件副本仍会保留。</p>
            <label>项目成员（每行一个姓名）<textarea rows={3} value={(draft.members||[]).join("\n")} onChange={e=>setDraft({...draft,members:e.target.value.split("\n")})}/></label>
            <p>删除姓名即可移除成员。未交付任务的负责人和接收人需要先完成交付。私有文档不会写入共享目录。</p></>:<p>当前工作区的所有成员均可查看和认领任务。</p>}
        </div>}
        {fields.filter(([key])=>!planner||key!=="goal").map(([key,label,hint,rows])=><label key={key}>{label}<textarea maxLength={8000} value={draft[key]} rows={rows} placeholder={hint} onChange={e=>setDraft({...draft,[key]:e.target.value})}/></label>)}
        </details>
        {error&&<p role="alert">{error}</p>}
        <button className="primary" disabled={saving||scanning||!draft.name.trim()}>{saving?"正在保存…":draft.id?"保存规划":planner?"创建并规划":"创建项目"}</button>
      </form>
    </dialog>
  </div>
}

type Row={id:string;title:string;status:string;phase?:string;approvedAt?:string;versionCount?:number;roadmap?:string[]};
export function ProjectPage({project:p,tab,tasks,board,open,status,draft,notice,manager,save,history,plan}:{
  notice:React.ReactNode;
  project:Project;tab:Tab;tasks:Row[];manager:boolean;save:(p:Project)=>Promise<void>;plan:()=>void;history:()=>void;
  draft:(value:RoadmapDraft)=>void;
  board:(phase?:Phase)=>void;open:(id:string)=>void;status:Record<string,string>
}){
  const [mode,setMode]=useState<RoadmapMode>();
  const [saved,setSaved]=useState("");
  function start(next:RoadmapMode){setSaved("");setMode(next)}
  const stamp=p.updatedAt?p.editor+" 更新于 "+new Date(p.updatedAt).toLocaleString("zh-CN"):"尚未填写项目规划";
  const note=<small className="pr-stamp">
    <span>{p.private?"私有项目 · "+((p.members?.length||0)+1)+" 位成员 · ":""}v{p.revision}</span>
    <span>负责人 {p.manager||p.creator}</span><span>{stamp}</span>
  </small>;
  if(tab==="architecture")return <article className="pr-page pr-doc">
    <div className="pr-label">ARCHITECTURE　/　{p.name}</div>
    <h2>总体架构</h2>{note}
    {notice}
    <ReadingView text={p.architecture||"暂未填写。可在「编辑规划」中说明各模块的职责、数据流与技术选型。"}/>
  </article>;
  if(tab==="roadmap")return <article className="pr-page pr-doc">
    <div className="pr-label">ROADMAP　/　{p.name}</div>
    <div className="pr-inline route-title">
      <h2>发展路线</h2>
      <div className="route-actions">
        <button onClick={history}><ProjectIcon name="history"/>版本历史</button>
        {manager&&<>
          <button onClick={plan}>主 Agent 规划</button>
          <button className="route-assist" onClick={()=>start("analyze")}><ProjectIcon name="changes"/>Agent 分析建议</button>
          <button className="route-edit" onClick={()=>start("all")}><ProjectIcon name="edit"/>编辑路线</button>
        </>}
      </div>
    </div>{note}
    {saved&&<p className="route-success" role="status">{saved}</p>}
    {mode&&manager&&<RoadmapEditor project={p} mode={mode} close={()=>setMode(undefined)} save={async next=>{
      await save(next);setSaved("已保存为 v"+(next.revision+1)+"，可在版本历史中对比或恢复。");setMode(undefined);
    }}/>}
    {notice}
    {entries.map(([key,label],i)=>{
      const rows=tasks.filter(t=>(t.phase||"now")===key);
      return <section key={key} className="pr-step">
        <span className="pr-index">0{i+1}</span>
        <div><div className="pr-inline"><h3>{label}</h3>
          <div className="route-actions"><button onClick={()=>board(key)}>已交付 {rows.filter(t=>t.status==="delivered").length} / {rows.length}　→</button>
          {manager&&<button aria-label={"编辑"+label} onClick={()=>start(key)}><ProjectIcon name="edit"/>编辑</button>}
          </div></div>
          <RoadmapPlan key={p[key]} text={p[key]} phase={key} draft={draft} rows={rows} status={status} open={open}/>
        </div>
      </section>
    })}
  </article>;
  return null;
}
