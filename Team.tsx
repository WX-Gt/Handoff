import {Workbench,type Pane} from "./Workbench";
import {WorkLauncher,WorkReview,labels as workLabels,type WorkMode,type WorkResult} from "./WorkReview";
import {Members} from "./Members";
import {Dispatch} from "./Dispatch";
import {Resources, PacketPreview, type Profile} from "./Execution";
import {ProjectChanges,pendingCount,type ChangeView} from "./ProjectChanges";
import {ProjectPicker,ProjectTabs,ProjectPage,phases,emptyProject,type Tab,type Project,type Phase} from "./Projects";
import {suggestLane,draftCriteria,type RoadmapDraft} from "./RoadmapPlan";
import {announceSession,bindSession,boundURL,sessionFetch,watchSession} from "./session";
import {TaskSettings,selectedAgent,type Agent,type AgentChoice} from "./AgentSelection";
import agents from "./agent-specs.json";
import specs from "./prompt-specs.json";
import {MoveTask} from "./MoveTask";
import ResultImport from "./ResultImport";
import {FileHandoff,Experience,WorkLog,Progress} from "./FileHandoff";
import {TaskAssistant} from "./TaskAssistant";

import VersionDiff from "./VersionDiff";
import DeliveryTimeline, {type DeliveryEvent} from "./DeliveryTimeline";
import WorkspaceFrame from "./WorkspaceFrame";
import {StatusPill,ReceiptIcon,TaskIcon} from "./TaskStatus";
import {workspace} from "./workspace";
import {PlanningHub} from "./Planning";
import {desktop,signalDesktop} from "./desktop";
import PromptComposer, {initialPlan, type Lane, type Plan} from "./PromptComposer";

import { ReadingView, Sources, type Evidence } from "./ReadingView";
import AgentPass from "./AgentPass";
import Inbox from "./Inbox";
import { FormEvent, useCallback, useEffect, useRef, useState } from "react";

type Status = "open" | "ready" | "queued" | "running" | "review" | "delivered" | "failed";
type Version = {tests?:string;work?:WorkResult;memory?:Record<string,Evidence[]>; body: string; summary: string; mode: string; at: string };
type Task = {planPool?:string;remote?:boolean;device?:string;dispatchId?:string;plannedMode?:WorkMode;workMode?:WorkMode;mergedAt?:string; execution?:Profile; projectId?:string;phase?:string; kitUpdated?:string; kitRevision?:number; revision?:number; versionCount?:number; promptPlan?:Plan;
  id: string;
  fileRun?:string;inHandoff?:boolean;syncRun?:boolean;
  agentProgress?:{seq:number;at:string;text:string;hasDraft:boolean};
  recall?:string;
  title: string;
  criteria: string;
  owner: string;
  status: Status;
  error: string; queuedAt?:string; startedAt?:string; approvedAt?:string; progress?:string;
  published?:string;synced?:boolean;proposal?:{text:string,base:number,at:string};parent?:string;recipient?:string;readAt?:string;creator: string;lane?:Lane;agent?:Agent;account?:string;kit?:Evidence[];
  versions: Version[];
  events?: DeliveryEvent[];
  feedback: string[];
};


const STATUS: Record<Status, string> = {
  open: "待认领",
  ready: "已认领",
  queued: "排队中",
  running: "Agent 执行中",
  review: "待验收",
  delivered: "已交付",
  failed: "执行失败",
};

function taskState(t:Task){
 if(t.status==="ready"&&(t.fileRun||t.inHandoff||t.syncRun))return t.syncRun?"设备接续中":"交接中";
 return STATUS[t.status]||t.status;
}
function searchText(t: Task): string {
  const kind = t.lane || "frontend";
  const agentID = selectedAgent(kind, t.agent || (t.account === "codex-local" ? "codex" : t.account === "claude-local" ? "claude" : "auto"));
  const merge = t.mergedAt ? "已合入" : t.workMode === "develop" && t.status === "delivered" ? "待合入" : "";
  return [t.title, t.owner, t.creator, taskState(t), agents[agentID]?.executor, t.workMode && workLabels[t.workMode], merge]
    .filter(Boolean).join(" ").toLowerCase();
}

const serif = { fontFamily: '"Noto Serif SC","Source Han Serif SC","Songti SC","SimSun",serif' };
const pre = { whiteSpace: "pre-wrap" as const, wordBreak: "break-word" as const, maxHeight: 360, overflow: "auto", margin: 0 };

async function api<T>(path: string, body?: unknown): Promise<T> {
  const init: RequestInit =
    body === undefined
      ? { credentials: "same-origin" }
      : {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        };
  const r = await sessionFetch(path, init);
  const text = await r.text();
  let data: any = {};
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    data = {};
  }
  if (!r.ok) throw new Error((data && data.error) || text || `请求失败（${r.status}）`);
  return data as T;
}

function when(at: string) {
  const d = new Date(at);
  return isNaN(d.getTime()) ? at : d.toLocaleString("zh-CN");
}

const sharedMessages = [
  ["换个 Agent，也能接着做。", "把项目约定和上一版成果一起交给它。"],
  ["这次改了什么？", "把两版放在一起，逐行看清变化。"],
  ["写下你期待的结果，", "也写下怎样才算完成。"],
  ["每一次修订，都有来由。", "带上反馈，让下一版更接近目标。"],
  ["把任务交出去时，", "也把当初这样决定的理由留下来。"],
  ["从项目全貌到手头这一步，", "看看今天的任务通向哪里。"],
];
const loginMessages = {
  solo: [...sharedMessages,
    ["一个人也能带一支小队。", "你定方向，Agent 分头执行。"],
    ["昨天做到哪儿了？", "从上次交付的版本继续。"],
  ],
  team: [...sharedMessages,
    ["认领一项任务，", "也接过团队积累的经验。"],
    ["谁在跟进，哪一版已通过？", "打开交付时间线，一起看进展。"],
  ],
};

function LoginMessage({solo}:{solo:boolean}) {
  const mode=solo?"solo":"team";
  const messages=loginMessages[mode];
  const key="handoff:login-message:"+mode;
  const [index]=useState(()=>{
    let last="";
    try { last=localStorage.getItem(key)??""; } catch {}
    const choices=messages.map((_,i)=>i).filter(i=>String(i)!==last);
    return choices[Math.floor(Math.random()*choices.length)];
  });
  useEffect(()=>{
    try { localStorage.setItem(key,String(index)); } catch {}
  },[key,index]);
  const [first,second]=messages[index];
  return <p className="login-message">{first}<br/>{second}</p>;
}

export default function Team() {
  const [solo,setSolo]=useState(false),[legacy,setLegacy]=useState(false),[creatorReview,setCreatorReview]=useState(false);
  const [me, setMe] = useState<string | null>(null);
  const [view,setView]=useState("全部");const [allTasks, setTasks] = useState<Task[]>([]);
  const [memory,setMemory]=useState("");
  const [projects,setProjects]=useState<Project[]>([]);
  const [projectId,setProjectId]=useState("default");
  const [tab,setTab]=useState<Tab>("overview");
  const [group,focusGroup]=useState("");
  const [phase,setPhase]=useState<Phase>("now");
  const [filter,setFilter]=useState<Phase|"">("");
  const activeProject=useRef(projectId);activeProject.current=projectId;
  const projectStamp=useRef<string|null>(null);
  const project=projects.find(p=>p.id===projectId)||emptyProject;
  const tasks=allTasks.filter(t=>(t.projectId||"default")===projectId);

  const [msg, setMsg] = useState("");
  const [busy, setBusy] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");

  const [draftPlans,setDraftPlans]=useState<Partial<Record<Lane,Plan>>>({});
  const [parent,P]=useState("");const [recipient,R]=useState("");const [manualLane,setLane]=useState<Lane>();const [title, setTitle] = useState("");
  const [criteria, setCriteria] = useState("");
  const lane=manualLane||((title+criteria).trim()?suggestLane(title+" "+criteria):"frontend");
  const [draftKey,setDraftKey]=useState(0);
  const [draftInput,setDraftInput]=useState("");
  function renewDraft(){setDraftInput("");setDraftKey(v=>v+1)}
  const [planGoal,seedPlan]=useState("");
  const [planner,launchPlanner]=useState<string|null>(null);
  const [changeView,setChangeView]=useState<ChangeView|null>(null);
  const [roadmapSource,setRoadmapSource]=useState<{phase:Phase;revision:number;scope:string;keys?:string[]}|null>(null);
  const [feedback, setFeedback] = useState<Record<string, string>>({});
  const [picked, setPicked] = useState<Record<string, number>>({});
  const [section,setSection]=useState<'board'|'inbox'>('board');
  const [selected,selectTask]=useState('');
  const [query,setQuery]=useState('');
  const publishDialog = useRef<HTMLDialogElement>(null);
  const evidenceDialog = useRef<HTMLDialogElement>(null);
  const [pinned,setPinned] = useState(false);
  const [table,setTable]=useState(()=>desktop&&!window.matchMedia("(max-width:760px)").matches);
  useEffect(()=>{
    const mobile=window.matchMedia("(max-width:760px)");
    const resetTable=()=>{if(mobile.matches)setTable(false)};
    mobile.addEventListener("change",resetTable);
    return ()=>mobile.removeEventListener("change",resetTable);
  },[]);
  const [mobileDetail,setMobileDetail] = useState(false);
  const listOffset = useRef(0);
  const [panel,showPanel]=useState<{id:string;pane:Pane}>({id:"",pane:"task"});
  const [toolsOpen,setToolsOpen]=useState(false);
  function openTask(id:string,pane:Pane="task") {
    setTable(false);showPanel({id,pane});
    selectTask(id);
    setPinned(false);
    setMobileDetail(true);
    if(window.matchMedia("(max-width:760px)").matches){
      listOffset.current=window.scrollY;
      requestAnimationFrame(()=>{window.scrollTo(0,0);document.getElementById("task-detail")?.focus({preventScroll:true})});
    }
  }
  function backToList(){
    setMobileDetail(false);
    requestAnimationFrame(()=>{document.querySelector<HTMLButtonElement>(".ws-list [aria-pressed=true]")?.focus({preventScroll:true});window.scrollTo(0,listOffset.current)});
  }
  const boardRequest = useRef(0);
  const [detail,setDetail]=useState<Task|null>(null);
  const [limit,setLimit]=useState(50);
  const [,tick]=useState(0);

  const loadMe = useCallback(async () => {
    try {
      const d = await api<{ user: string; mode: string;sessionTag?:string;legacyCLI?:string;creatorReview?:string }>("/api/me");
      bindSession(d.sessionTag||"");
      setCreatorReview(d.creatorReview==="true");setSolo(d.mode==="solo");setLegacy(d.legacyCLI==="1");
      if(d.user){
        try{
          const linked=new URLSearchParams(location.search).get("project");
          setProjectId(linked||localStorage.getItem("handoff:project:"+d.user)||"default");
          if(linked)history.replaceState(null,"",location.pathname+location.hash);
        }catch{}
      }
      setMe(d.user || "");
      if(!d.user)signalDesktop("error");
    } catch {
      setMe("");
      signalDesktop("error");
    }
  }, []);

  const loadBoard = useCallback(async () => {
    const request=++boardRequest.current;
    try {
      const d = await api<{tasks:Task[];projectStamp:string;memory:string}>("/api/board?summary=1");
      if(request!==boardRequest.current)return;
      if(projectStamp.current!==d.projectStamp){
        const items=await api<Project[]>("/api/projects");
        if(request!==boardRequest.current)return;
        if(projectStamp.current!==null&&!items.some(p=>p.id===activeProject.current)){
          window.location.reload();return;
        }
        setProjects(items);
        setProjectId(id=>items.some(p=>p.id===id)?id:"default");
        projectStamp.current=d.projectStamp;
      }
      setTasks(d.tasks);
      setMemory(d.memory||"");

    } catch (err) {
      if(request===boardRequest.current){
        setMsg((err as Error).message);
        if(projectStamp.current===null)signalDesktop("error");
      }
    }
  }, []);

  useEffect(()=>{loadMe()},[loadMe]);

  useEffect(()=>{
    if(!me)return;
    const stopWatching=watchSession();
    const events=new EventSource(boundURL("/api/events"));
    let fallback:number|undefined;
    events.onmessage=()=>{
      window.clearInterval(fallback);
      fallback=undefined;
      loadBoard();
    };
    events.onerror=()=>{
      if(fallback===undefined){
        loadBoard();
        fallback=window.setInterval(loadBoard,15000);
      }
    };
    loadBoard();
    return ()=>{
      stopWatching();events.close();
      window.clearInterval(fallback);
      boardRequest.current++;
    };
  },[me,loadBoard]);

  async function auth(kind: "login" | "register", e?: FormEvent) {
    e?.preventDefault();
    if (!name.trim() || !password) {
      setMsg("请填写姓名与密码。");
      return;
    }
    setBusy(kind);
    setMsg("");
    try {
      await api(`/api/${kind}`, { name: name.trim(), password });
      setPassword("");
      await loadMe();announceSession();
    } catch (err) {
      setMsg((err as Error).message);
    } finally {
      setBusy("");
    }
  }

  async function logout() {
    setBusy("logout");
    try {
      await api("/api/logout", {});
      announceSession();
    } catch (err) {
      setMsg((err as Error).message);
    } finally {
      setBusy("");
      bindSession("");launchPlanner(null);setLane(undefined);renewDraft();setName("");setPassword("");setMsg("");boardRequest.current++;
      setTasks([]);setDetail(null);setTitle("");setCriteria("");setDraftPlans({});setFeedback({});setPicked({});setQuery("");selectTask("");P("");R("");setMobileDetail(false);setView("全部");setSection("board");
      setChangeView(null);projectStamp.current=null;setProjects([]);setProjectId("default");setTab("overview");setFilter("");setPhase("now");setPinned(false);
      setRoadmapSource(null);
      setMe("");
    }
  }

  function switchTab(next:Tab){
    if(next==="tasks"&&desktop)setTable(!window.matchMedia("(max-width:760px)").matches);
    showPanel({id:"",pane:"task"});setTab(next);setMsg("");setPinned(false);setMobileDetail(false);
    document.querySelector(".ws-body")?.scrollTo(0,0);
    if(window.matchMedia("(max-width:760px)").matches)window.scrollTo(0,0);
  }
  function switchProject(id:string){
    launchPlanner(null);seedPlan("");
    setChangeView(null);
    setRoadmapSource(null);
    try{localStorage.setItem("handoff:project:"+me,id)}catch{}
    setProjectId(id);switchTab("overview");setSection("board");
    selectTask("");setDetail(null);setFilter("");setView("全部");setQuery("");setLimit(50);
    setLane(undefined);renewDraft();setFeedback({});setPicked({});setTitle("");setCriteria("");setDraftPlans({});P("");R("");setPhase("now");
  }
  async function saveProject(draft:Project,ticket?:string,engine?:string){
    const saved=await api<Project>("/api/projects",draft);
    setProjects(rows=>rows.some(p=>p.id===saved.id)?rows.map(p=>p.id===saved.id?saved:p):[...rows,saved]);
    if(!draft.id){
      switchProject(saved.id);
      if(engine)launchPlanner(engine);
      if(ticket)try{await workspace("bind",saved.id,{ticket})}
      catch(e){setMsg("项目已创建，本机目录未关联。"+(e as Error).message+" 可在项目管理 → 项目配置中重新关联。")}
    }
    await loadBoard();
  }
  function goBoard(stage?:Phase,id="",pane:Pane="task"){
    setSection("board");switchTab("tasks");setQuery("");setView("全部");setFilter(stage||"");selectTask(id);
    if(id)openTask(id,pane);
  }
  function draftRoadmap(draft:RoadmapDraft){
    if(busy)return;
    const pending=draftInput || title || criteria || parent || recipient || Object.keys(draftPlans).length;
    if(pending && !window.confirm("发布表单中有未提交的内容。要用所选计划替换当前草稿吗？"))return;
    setRoadmapSource({phase:draft.phase,revision:project.revision,scope:draft.scope,keys:draft.keys});
    setTitle(draft.title);setCriteria(draftCriteria(draft.scope,draft.lane));setPhase(draft.phase);
    renewDraft();setLane(draft.lane);setDraftPlans({});P("");R("");setMsg("");
    publishDialog.current?.showModal();
    publishDialog.current?.scrollTo(0,0);
  }
  function changeLane(next:Lane){
    if(roadmapSource && criteria===draftCriteria(roadmapSource.scope,lane)){
      setCriteria(draftCriteria(roadmapSource.scope,next));
    }
    setLane(next);
  }
  async function act(payload: {kitUpdated?:string;workMode?:WorkMode;baseline?:string;resourceKeys?:string[];executionVersion?:number;roadmap?:string[];planRevision?:number;projectId?:string;phase?:Phase;agent?:AgentChoice;report?:string; promptPlan?:Plan; action: string; id?: Task["id"];parent?:string;recipient?:string;lane?:string; title?: string; criteria?: string; version?: number; feedback?: string }, ok?: (result:Task) => void) {
    const key = `${payload.action}:${payload.id ?? ""}`;
    setBusy(key);
    setMsg("");
    try {
      const result=await api<Task>("/api/action", payload);
      ok?.(result);
      await loadBoard();
    } catch (err) {
      setMsg((err as Error).message);
    } finally {
      setBusy("");
    }
  }

  function publish(e: FormEvent) {
    e.preventDefault();
    if (!title.trim() || !criteria.trim()) {
      setMsg("请填写任务标题与验收标准。");
      return;
    }
    const linked=roadmapSource?.phase===phase&&roadmapSource.revision===project.revision;
    const resourceKeys=new FormData(publishDialog.current!.querySelector("form")!).getAll("resourceKey").map(String);
    act({ action: "create",projectId,phase,resourceKeys,executionVersion:project.execution?.version,roadmap:linked?roadmapSource.keys:undefined,planRevision:linked?project.revision:undefined,agent:"external",promptPlan:draftPlans[lane]||initialPlan(lane),lane,parent,recipient:recipient.trim(), title: title.trim(), criteria: criteria.trim() }, created => {
      setLane(undefined);renewDraft();setTitle("");setTable(false);showPanel({id:"",pane:"task"});setTab("tasks");setFilter("");setPhase("now");
      setDraftPlans({});setCriteria("");P("");R("");setSection("board");setQuery("");setView("全部");selectTask("");publishDialog.current?.close();setMobileDetail(false);
      if(roadmapSource){setRoadmapSource(null);openTask(created.id)}
    });
  }

  // 统计严格按原始 status：review 只计入待验收，delivered 只计入已交付。
  function countOf(status: Status): number {
    return tasks.filter((t) => t.status === status).length;
  }

  const visible=tasks.filter(t=>!filter||(t.phase||"now")===filter).filter(t=>view==="全部"||(view==="待我处理"&&(t.status==="open"||t.owner===me&&["ready","failed"].includes(t.status)||(t.remote||creatorReview?t.creator:t.owner)===me&&t.status==="delivered"&&t.workMode==="develop"&&!t.mergedAt))||(view==="待我验收"&&(t.remote||creatorReview?t.creator:t.owner)===me&&t.status==="review")||(view==="交付给我"&&t.recipient===me&&t.status==="delivered"));
  const shown=visible.filter(t=>searchText(t).includes(query.trim().toLowerCase()));
  const current=shown.find(t=>t.id===selected)||shown[0];
  const detailID=!table&&section==="board"&&tab==="tasks"?current?.id:undefined;
  const revision=current?.revision;
  useEffect(()=>{
    if(!detailID)return;
    let active=true;
    let retry:number|undefined;
    async function refresh(){
      try{
        const task=await api<Task>("/api/tasks/"+encodeURIComponent(detailID!));
        if(active)setDetail(task);
      }catch(err){
        if(active){
          setMsg((err as Error).message);
          retry=window.setTimeout(refresh,10000);
        }
      }
    }
    refresh();
    return ()=>{active=false;window.clearTimeout(retry)};
  },[detailID,revision,me]);
  useEffect(()=>{
    if(!detailID||detail?.id!==detailID||detail.status!=="running")return;
    const timer=window.setInterval(()=>tick(n=>n+1),1000);
    return ()=>window.clearInterval(timer);
  },[detailID,detail?.id,detail?.status]);
  useEffect(()=>setLimit(50),[query,view,filter]);
  const manager=(project.manager||project.creator)===me;
  const pending=pendingCount(project);
  const area=section==="board"&&(tab==="architecture"||tab==="roadmap")?tab:undefined;
  const count=pendingCount(project,area);
  const notice=count>0&&(section==="board"||manager)?<div className="pc-banner">
    <span>{count} 项{area==="architecture"?"架构":area==="roadmap"?"路线":"项目"}变更待确认</span>
    <button onClick={()=>setChangeView({page:"list",area})}>{manager?"审阅提议":"查看提议"} →</button>
  </div>:null;
  const unread=(manager?pending:0)+tasks.filter(t=>t.recipient===me&&t.status==="delivered"&&!t.readAt).length;
  function startPublish(){
    if(!title&&!criteria)setPhase(tab==="tasks"?filter||"now":"now");
    setMsg("");publishDialog.current?.showModal();
    publishDialog.current?.scrollTo(0,0);
    publishDialog.current?.querySelector<HTMLInputElement>("#task-title")?.focus({preventScroll:true});
  }
  const brand=<span className="ws-brand"><img src="/handoff.svg" width="36" height="36" alt=""/> Handoff</span>;
  if (me === null || (me && !projects.length && !msg)) {
    return <div className="hf-opening" role="status"><img src="/handoff.svg" alt="" width={66} height={66}/>Handoff<small>{me?"正在读取项目":"正在连接工作台"}</small></div>;
  }

  if (!me) {
    return (
      <main className="login-shell">
        <section className="login-story">{brand}<p className="eyebrow">{solo?"PERSONAL WORKSPACE":"TEAM WORKSPACE"}</p><h1>协作交付工作台</h1><LoginMessage solo={solo}/></section>
        <form className="login-form" onSubmit={(e) => auth("login", e)} aria-labelledby="auth-title">
          <p className="eyebrow">MEMBER ACCESS</p><h2 id="auth-title">{solo?"个人工作区登录":"成员登录"}</h2>
          <label htmlFor="auth-name">姓名</label>
          <input id="auth-name" className="block" autoComplete="username" value={name} onChange={(e) => setName(e.target.value)} required />
          <label htmlFor="auth-pass">密码</label>
          <input id="auth-pass" className="block" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
          <div className="row">
            <button type="submit" className="primary" disabled={!!busy}>登录</button>
            <button type="button" disabled={!!busy} onClick={() => auth("register")}>{solo?"首次创建个人账号":"注册新账号"}</button>
          </div>
        {msg && <p role="alert">{msg}</p>}
        </form>
      </main>
    );
  }

  const reviewCount = countOf("review");
  const deliveredCount = countOf("delivered");

  return (
    <WorkspaceFrame
      picker={<ProjectPicker projects={projects} current={project} disabled={!!busy} change={switchProject}/>}
      tabs={<ProjectTabs plan={()=>launchPlanner("")} key={project.id} solo={solo} project={project} tab={tab} change={switchTab} me={me} save={saveProject} configure={async(profile,uploads,architecture,revision)=>{
        await api("/api/execution",{projectId,profile,uploads,architecture,revision});
        await loadBoard();
      }} review={page=>setChangeView({page})}/>}
      solo={solo} me={me} section={section} unread={unread}
      onSection={s=>{setSection(s);if(s==="board")switchTab("overview")}} onLogout={logout}
      onPublish={startPublish}>      {msg && <p className="notice" role="alert">{msg}</p>}
      {manager&&project.id&&<PlanningHub key={project.id+":"+me} project={project} tasks={tasks} api={api} reload={loadBoard} solo={solo} showNotice={section==="board"&&(tab==="overview"||tab==="roadmap"||tab==="dispatch")} launch={planner} initialGoal={planGoal} setLaunch={value=>{launchPlanner(value);if(value===null)seedPlan("")}} open={id=>goBoard(undefined,id)}/>}
      {changeView&&project.id&&<ProjectChanges key={project.id} view={changeView} me={me} project={project} tasks={tasks} api={api} refresh={loadBoard}
        close={()=>setChangeView(null)} open={id=>{setChangeView(null);setPicked(old=>({...old,[id]:(tasks.find(t=>t.id===id)?.versionCount||1)-1}));goBoard(undefined,id)}}
        draft={(name,body)=>{
          if((draftInput||title||criteria||parent||recipient||Object.keys(draftPlans).length)&&!window.confirm("用提议替换当前未发布的草稿吗？"))return;
          setChangeView(null);setSection("board");setRoadmapSource(null);setTitle(name);setCriteria(body);setPhase("next");
          renewDraft();setLane("document");setDraftPlans({});P("");R("");setMsg("");
          requestAnimationFrame(()=>publishDialog.current?.showModal());
        }}/>}
      {section==="inbox"?<>{notice}<Inbox tasks={tasks} me={me} onRead={id=>act({action:"read",id})}/></>:<>
      <dialog ref={publishDialog} id="publish-panel" aria-labelledby="new-title"><form className="paper" onSubmit={publish} aria-labelledby="new-title">
        <TaskAssistant key={projectId+":"+draftKey} project={project} current={{title,criteria,lane,phase}}
          close={()=>publishDialog.current?.close()}
          source={roadmapSource?"　/　来自发展路线 · "+phases[roadmapSource.phase]:undefined}
          sessionUser={me} text={draftInput} write={setDraftInput}
          duplicates={tasks.map(t=>t.title)} locked={busy==="create:"||!project.id}
          apply={(next,restore)=>{
            setTitle(next.title);setCriteria(next.criteria);setPhase(next.phase);
            setLane(restore&&!next.title&&!next.criteria?undefined:next.lane);setMsg("");
          }}>
        {msg && <p role="alert">{msg}</p>}
        {roadmapSource && <div className="roadmap-note">
          已按所选计划起草，请核对任务类型与验收标准。
          {(roadmapSource.revision!==project.revision||roadmapSource.phase!==phase) && <p role="alert">规划或阶段已变化，发布后只计入所选阶段，不再关联原条目。</p>}
          {tasks.some(t=>(t.phase||"now")===phase && t.title===title.trim()) && <p role="alert">本阶段已有同名任务，请确认是否需要重复发布。</p>}
        </div>}
        {!roadmapSource&&title.trim()&&tasks.some(t=>t.title===title.trim())&&<p role="alert">项目中已有同名任务，请核对后再发布。</p>}
        <label htmlFor="task-title">任务标题</label>
        <input id="task-title" placeholder="简要说明要完成的工作" value={title} onChange={e=>setTitle(e.target.value)} required />
        <label htmlFor="task-criteria">任务描述与验收标准</label>
        <textarea id="task-criteria" rows={roadmapSource?7:6} placeholder="说明希望得到的结果，以及如何判断完成。" value={criteria} onChange={e=>setCriteria(e.target.value)} required />
        <TaskSettings key={projectId+draftKey} lane={lane} onLane={changeLane} manual={!!manualLane} reset={()=>setLane(undefined)}
          summary={project.execution&&<Resources key={projectId+":"+project.execution.version+lane} profile={project.execution} lane={lane} agent="external"
            query={title+" "+criteria} memory={[project.goal,project.architecture,project[phase],project.memory].filter(Boolean)} />}>
        <div className="publish-pair">
          <label>规划阶段<select value={phase} onChange={e=>setPhase(e.target.value as Phase)}>{Object.entries(phases).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select></label>
          <label>所属需求<select value={parent} onChange={e=>P(e.target.value)}><option value="">独立任务</option>{tasks.filter(t=>t.status!=="delivered"&&!t.dispatchId).map(t=><option key={t.id} value={t.id}>{t.title}</option>)}</select></label>
        </div>
        {!solo&&<label>交付接收人（选填）<input value={recipient} onChange={e=>R(e.target.value)} placeholder="已注册成员姓名"/></label>}
        <PromptComposer lane={lane} plan={draftPlans[lane]||initialPlan(lane)} onChange={plan=>setDraftPlans(current=>({...current,[lane]:plan}))}/>
        </TaskSettings>
        </TaskAssistant>
      </form></dialog>

      {!project.id?<p role="status">正在加载项目…</p> :["overview","library","journal"].includes(tab)?
        <Workbench creatorReview={creatorReview} key={projectId+tab+me} api={api} me={me} tab={tab} tasks={tasks} project={project} notice={notice} change={next=>next==="tasks"?goBoard():switchTab(next)} publish={startPublish} open={(id,pane)=>{
          setPicked(old=>{const copy={...old};delete copy[id];return copy});
          goBoard(undefined,id,pane);
        }}/>:tab==="members"&&!solo?<Members key={project.id} project={project} me={me} api={api} tasks={tasks} open={id=>goBoard(undefined,id)}/>:tab==="dispatch"?
        <Dispatch planProject={manager?goal=>{seedPlan(goal);launchPlanner(goal?"external":"")}:undefined} legacy={legacy} key={project.id} project={project} solo={solo} me={me} initial={group} tasks={tasks} api={api} reload={loadBoard} open={id=>{setPicked(p=>{const next={...p};delete next[id];return next});goBoard(undefined,id)}}/>:tab!=="tasks"?
        <ProjectPage plan={()=>launchPlanner("")} key={projectId+tab} project={project} tab={tab} manager={manager} save={saveProject} history={()=>setChangeView({page:"history"})} board={goBoard} open={id=>goBoard(undefined,id)} tasks={tasks} status={STATUS} draft={draftRoadmap} notice={notice}/>:<>
      <section className={"board"+(mobileDetail?" mobile-detail":"")+(toolsOpen||query||filter?" filters-open":"")} aria-labelledby="board-title"><div className="ws-board-head"><h2 id="board-title">任务看板</h2><small className="board-totals">
        <button className="board-mode" type="button" onClick={()=>{setTable(!table);setMobileDetail(false);setPinned(false)}}>
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.3" aria-hidden="true"><rect x="1.5" y="2" width="13" height="12" rx="2"/><path d={table?"M6 2v12":"M2 6h12M2 10h12"}/></svg>
          {table?"分栏视图":"表格视图"}
        </button>
        <span>待验收 {reviewCount}　已交付 {deliveredCount}</span>
      </small><button className="mobile-filter" aria-expanded={!!(toolsOpen||query||filter)} onClick={()=>{if(query||filter){setFilter("");setQuery("");setToolsOpen(false)}else setToolsOpen(!toolsOpen)}}>{query||filter?"清除筛选":toolsOpen?"收起":"搜索与筛选"}</button><input aria-label="搜索任务" type="search" placeholder="搜索任务或成员" value={query} onChange={e=>setQuery(e.target.value)}/></div>
      <nav aria-label="任务筛选" className="ws-filters"><select aria-label="筛选规划阶段" value={filter} onChange={e=>{setFilter(e.target.value as Phase|"");setPinned(false)}}><option value="">全部阶段</option>{Object.entries(phases).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select>{["全部","待我处理","待我验收","交付给我"].map(x=><button type="button" key={x} aria-pressed={view===x} onClick={()=>{setView(x);setMobileDetail(false);setPinned(false)}}>{x}</button>)}</nav>
      {shown.length===0?<p className="ws-empty">{query?"没有匹配的任务。":"此视图暂无任务。"}</p>:table?<div className="ws-split board-table">
       <table aria-label="项目交付"><thead><tr><th>任务名称</th><th>负责人</th><th>状态</th></tr></thead>
        <tbody>{shown.slice(0,limit).map(t=><tr key={t.id} onClick={()=>openTask(t.id)}>
          <td><button type="button" onClick={e=>{e.stopPropagation();openTask(t.id)}}><TaskIcon lane={t.lane}/>{t.title}</button></td>
          <td>{t.owner||"—"}</td><td><StatusPill task={t} label={taskState(t)}/></td>
        </tr>)}</tbody>
       </table>
       {shown.length>limit&&<button className="board-more" onClick={()=>setLimit(n=>n+50)}>加载更多任务</button>}
      </div>:<div className={"ws-split"+(pinned?" has-evidence":"")}>
       <aside className="ws-list" aria-label="任务列表"><div className="ws-caption">任务列表 · {shown.length}</div>{shown.slice(0,limit).map(t=><button key={t.id} aria-pressed={current?.id===t.id} onClick={()=>openTask(t.id)}><StatusPill task={t} label={taskState(t)}/><strong>{t.title}</strong><small>{t.owner||"等待认领"} · {t.lane==="frontend"?"前端":t.lane==="backend"?"后端":"研发评估"}{t.workMode&&" · "+(t.mergedAt?"已合入":t.workMode==="develop"&&t.status==="delivered"?"待合入":workLabels[t.workMode])}</small></button>)}{shown.length>limit&&<button onClick={()=>setLimit(n=>n+50)}>加载更多任务</button>}</aside>
       {detail && detail.id===detailID && [detail].map(t=>{
            const id = String(t.id);
            const pane=panel.id===id?panel.pane:"task";
            const experiences=t.kit?.filter(k=>k.id.startsWith("exp-"))||[];
            function choosePane(next:Pane){
              showPanel({id,pane:next});setPinned(false);
              document.querySelector(".reading-area")?.scrollTo(0,0);
              if(window.matchMedia("(max-width:760px)").matches)document.querySelector(".detail-nav")?.scrollIntoView({block:"nearest"});
            }
            const versions = t.versions || [];
            const canReview=(t.remote||creatorReview?t.creator:t.owner)===me;
            const isOwner = t.owner === me&&!t.remote;
            const kind=t.lane||"frontend";
            const agentID=selectedAgent(kind,t.agent||(t.account==="codex-local"?"codex":t.account==="claude-local"?"claude":"auto"));

            const sel = Math.min(picked[id] ?? versions.length - 1, versions.length - 1);
            const external=agentID==="external";
            const waiting=t.dispatchId===id&&!versions.length;
            const canImport=!waiting&&isOwner && t.status==="ready" && sel===versions.length-1;
            const handoffURL=boundURL(`/handoff/${encodeURIComponent(id)}?version=${sel+1}`);
            const v = sel >= 0 ? versions[sel] : undefined;
            const fb = feedback[id] ?? "";
            const b = (a: string) => busy === `${a}:${t.id}`;
            return (
              <div key={id} className="reading-area"><article id="task-detail" tabIndex={-1} className="item ws-detail" aria-labelledby={`t-${id}`}>
                <button className="back-to-list" onClick={backToList}>‹ 返回任务列表</button><h3 id={`t-${id}`}>{t.title}</h3>
                <dl className="task-meta"><div><dt>状态</dt><dd><StatusPill task={t} label={taskState(t)}/></dd></div><div><dt>阶段</dt><dd>{phases[(t.phase||"now") as Phase]}</dd></div><div><dt>发布者</dt><dd>{t.creator || "—"}</dd></div><div><dt>负责人</dt><dd>{t.owner || "尚无"}</dd></div></dl>
                <nav className="detail-nav" aria-label="任务详情">
                  {(["task","memory","record"] as const).map((key,i)=><button key={key} aria-pressed={pane===key} onClick={()=>choosePane(key)}>{["任务","记忆","记录"][i]}</button>)}
                </nav>
                <div className="task-pane" hidden={pane!=="task"}>
                {t.remote&&<p>成员设备 · {t.device}　审核与合入 · {t.creator}{t.status==="ready"&&"　请在调度中心完成文件授权，由成员在设备上启动执行。"}</p>}
                {t.dispatchId&&<button onClick={()=>{focusGroup(t.dispatchId!);switchTab("dispatch")}}>返回调度中心</button>}
                <div className="criteria-block" hidden={t.status==="delivered"}>
                {t.dispatchId===id?<p className="task-routing">{waiting?"子任务全部验收后，系统将自动生成汇总候选。":"调度计划 · 交付汇总"}</p>:<p className="task-routing"><strong>验收标准</strong><span>{specs[kind].label}{t.workMode&&" · "+workLabels[t.workMode]}</span></p>}
                <div className="criteria-inline">{t.criteria}</div></div>
                {canReview && t.status === "review" && sel === versions.length - 1 && v && (
                  <div className="decision-row"><button type="button" className="primary" disabled={b("approve")} onClick={() => act({ action: "approve", id: t.id, version: sel + 1 },saved=>{if(saved.workMode==="develop"){setView("全部");setQuery("");selectTask(id)}})}>通过第 {sel + 1} 版</button><details><summary>退回修订</summary>
                    <label htmlFor={`fb-${id}`}>退回意见（退回时必填）</label>
                    <textarea
                      id={`fb-${id}`}
                      className="block"
                      rows={2}
                      value={fb}
                      onChange={(e) => setFeedback((f) => ({ ...f, [id]: e.target.value }))}
                    />
                    <div className="row" style={{ gap: 8 }}>
                      <button
                        type="button"
                        disabled={b("reject") || !fb.trim()}
                        onClick={() =>
                          act({ action: "reject", id: t.id, version: sel + 1, feedback: fb.trim() }, () =>
                            {setFeedback((f) => ({ ...f, [id]: "" }));setPicked(old=>{const copy={...old};delete copy[id];return copy})}
                          )
                        }
                      >
                        退回并附意见
                      </button>
                    </div>
                  </details></div>
                )}
                {canImport&&<FileHandoff project={project.id} criteria={t.criteria} lane={t.lane} key={[id,t.kitUpdated,versions.length].join(":")} api={api} id={id} run={t.fileRun} version={versions.length} kitUpdated={t.kitUpdated} url={handoffURL} refresh={loadBoard} preview={experiences.length>0&&<div className="recall-preview">
                    <button onClick={()=>choosePane("memory")}>匹配 {experiences.length} 条经验 · 查看全部依据 →</button>
                    <div>{experiences[0].body}</div><small>{experiences[0].name}</small>
                  </div>}>
                  {!t.syncRun&&<ResultImport key={[id,t.fileRun,versions.length,t.kitRevision].join(":")} busy={!!busy} submit={report=>act({action:"import-result",id,report},()=>setPicked(old=>({...old,[id]:versions.length})))}/>}
                </FileHandoff>}
                {t.status==="ready"&&t.agentProgress&&<section className="kit-progress" aria-label="Agent 进度">
                  <div className="kit-stamp"><b>Agent 进度 · #{t.agentProgress.seq}</b>
                    <small>{when(t.agentProgress.at)}{t.agentProgress.hasDraft&&" · 已保存草稿"}</small>
                  </div>
                  <Progress value={t.agentProgress.text}/>
                </section>}
                {!waiting&&isOwner&&<AgentPass id={id} occupied={!!(t.fileRun||t.syncRun||t.workMode)}/>}

                {!waiting&&t.status==="ready"&&!canImport&&!t.remote&&<p>{isOwner?"切换到最新版本后可交接。":"等待负责人回交。"}</p>}
                {["running","queued","failed"].includes(t.status) && <section className="run-progress" aria-label="任务进度">
                  <h4>执行进度</h4>
                  <p role="status">{t.status==="running" ? t.progress || "正在处理任务" : t.status==="queued"?"等待执行":t.error||"执行中断"}</p>
                  {t.queuedAt&&<small>入队 {when(t.queuedAt)}</small>}
                  {t.startedAt && t.queuedAt && Date.parse(t.startedAt)>=Date.parse(t.queuedAt)&&<small>开始 {when(t.startedAt)}{t.status==="running"&&" · 已运行 "+Math.max(0,Math.floor((Date.now()-Date.parse(t.startedAt))/1000))+" 秒"}</small>}
                  {versions.length>0&&<small>第 {versions.length} 版 · {when(versions[versions.length-1].at)}</small>}
                </section>}
                <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
                  {t.status === "open" && !t.owner && (
                    <button type="button" className="primary" disabled={b("claim")} onClick={() => act({ action: "claim", id: t.id })}>
                      以「{me}」身份认领
                    </button>
                  )}
                  {legacy && !external && !t.fileRun && isOwner && (t.status === "ready" || t.status === "failed") && (
                    <details><summary>兼容旧版项目执行</summary><WorkLauncher key={id+t.status+t.kitRevision} initial={t.workMode||t.plannedMode} solo={solo} id={id} lane={kind} profile={t.execution} busy={!!busy} retry={t.status==="failed"} run={workMode=>act({action:"queue",id,version:versions.length,workMode,kitUpdated:t.kitUpdated})}/></details>
                  )}
                  {isOwner && t.status==="failed" && <button type="button" disabled={!!busy} onClick={()=>act({action:"prepare-manual",id,version:versions.length},()=>setPicked(old=>({...old,[id]:versions.length||0})))}>恢复文件交接</button>}
                </div>

                {t.status==="delivered"&&<div className="delivery-bar">
                  <strong><ReceiptIcon/>已验收 · 第 {versions.length} 版{t.mergedAt&&" · 已合入项目"}</strong>
                  <a className="primary" href={boundURL('/delivery/'+encodeURIComponent(id))} download>下载交付物</a>
                </div>}
                {versions.length > 0 && (
                  <details open={["review","delivered"].includes(t.status)}>
                    <summary>{t.status==="delivered"?(sel===versions.length-1?"交付成果":"历史版本 · 第 "+(sel+1)+" 版"):"候选版本（共 "+versions.length+" 版）"}</summary>
                    <div className="version-picker" hidden={versions.length===1&&t.status==="delivered"}>
                    <label htmlFor={`ver-${id}`}>选择版本</label>
                    <select id={`ver-${id}`} value={sel} onChange={(e) => setPicked((p) => ({ ...p, [id]: Number(e.target.value) }))}>
                      {versions.map((x, i) => (
                        <option key={i} value={i}>第 {i + 1} 版 · {x.mode} · {when(x.at)}</option>
                      ))}
                    </select>
                    </div>
                    {v && (
                      <>
                        {v.summary&&t.status!=="delivered"&&<p><strong>摘要：</strong>{v.summary}</p>}
                        {v.tests&&<details open><summary>Agent 提交的验证记录</summary><pre style={pre}>{v.tests}</pre></details>}
                        {v.work&&<WorkReview key={id+sel} work={v.work} id={id} solo={solo} root={t.execution?.root} busy={!!busy} merged={sel===versions.length-1?t.mergedAt:undefined}
                          merge={canReview&&sel===versions.length-1&&t.status==="delivered"&&!t.mergedAt?()=>act({action:"merge",id,version:sel+1,baseline:v.work!.baseline}):undefined}/>}
                        <VersionDiff key={versions.length} versions={versions} target={sel}>
                          {(t.lane === "document" || v.work) && v.body.length<=160_000 ? <section aria-label={`第 ${sel + 1} 版内容`}><ReadingView text={v.body}/></section> : <pre style={pre} aria-label={`第 ${sel + 1} 版内容`}>{v.body}</pre>}
                        </VersionDiff>
                      </>
                    )}
                  </details>
                )}


                {t.status==="delivered"&&<details><summary>原任务与验收标准</summary><div className="criteria-inline">{t.criteria}</div></details>}
                {project.private&&t.lane==="document"&&t.status==="delivered"&&!t.published&&<p>已归档至私有项目，未写入共享目录。</p>}{t.published&&<p>已写回团队目录：{t.published}</p>}{memory==="mem0"&&isOwner&&t.status==="delivered"&&t.lane==="document"&&<button disabled={!!busy||t.synced} onClick={()=>act({action:"sync",id:t.id,version:versions.length})}>{t.synced?"已提交 Mem0":"将获批文档提交到 Mem0"}</button>}
                {t.parent&&<p>所属需求：{tasks.find(x=>x.id===t.parent)?.title}</p>}{tasks.some(x=>x.parent===t.id)&&<p>子任务交付：{tasks.filter(x=>x.parent===t.id&&x.status==="delivered").length} / {tasks.filter(x=>x.parent===t.id).length}</p>}{t.recipient&&<p>交付接收人：@{t.recipient} {t.readAt?"已读":""}</p>}
 {t.proposal&&<details open><summary>外部主 Agent 的分工建议 · 基于 v{t.proposal.base}</summary><pre style={pre}>{t.proposal.text}</pre>{!t.dispatchId&&isOwner&&t.status!=="delivered"&&<button onClick={()=>{setRoadmapSource(null);setLane(undefined);renewDraft();P(id);setTitle("");setCriteria(t.proposal!.text);publishDialog.current?.showModal(); }}>据此起草子任务</button>}</details>}
                {t.feedback?.length > 0 && (
                  <p><strong>最近反馈：</strong>{t.feedback.at(-1)}</p>
                )}
                {t.workMode==="develop"&&<p className="ws-foot">由认领人验收候选版本。隔离开发的文件变更需单独确认合入。</p>}
                {v?.memory && <button className="evidence-toggle" onClick={()=>{if(window.matchMedia("(min-width:1200px)").matches)setPinned(!pinned);else evidenceDialog.current?.showModal()}}>{pinned?"收起依据":"固定依据对照"} · 第 {sel+1} 版</button>}
                  {t.status==="delivered"&&(manager||isOwner)&&<button onClick={()=>setChangeView({page:"compose",task:id})}>发起变更提议</button>}
                {t.creator===me && (!t.owner||isOwner) && (!project.private||project.creator===me) &&
                !t.planPool&&!t.parent&&!tasks.some(x=>x.parent===t.id)&&!versions.length&&!t.proposal&&!t.fileRun&&!t.queuedAt&&["open","ready"].includes(t.status)&&
                <MoveTask key={id} projects={projects} current={project} busy={!!busy} move={(target,stage)=>
                  act({action:"move",id,projectId:target.id,phase:stage},()=>{switchProject(target.id);goBoard(stage,id)})}/>}
                </div>
                <div className="task-pane" hidden={pane!=="memory"}>
                {manager&&t.status==="delivered"&&versions.length>0&&<Experience key={id} active={pane==="memory"} api={api} id={id} version={versions.length} lane={kind} body={versions.at(-1)!.body} progress={versions.at(-1)!.memory?.["接续记录"]?.[0]?.body}/>}
                <details open className="evidence-list"><summary>交接依据 · {t.kit?.length||0} 条{t.kit?.some(k=>k.id.startsWith("exp-"))?" · 含 "+t.kit.filter(k=>k.id.startsWith("exp-")).length+" 条经验":""}</summary>
                <Sources items={[...experiences,...(t.kit||[]).filter(k=>!k.id.startsWith("exp-"))]}/>
                {t.kitUpdated && <p role="status">最近获取于 {when(t.kitUpdated)} · 资料版本 {t.kitRevision||0}</p>}
                {t.recall&&<p>本次经验检索 · {t.recall}</p>}
                {!t.syncRun&&t.fileRun&&canImport&&<p>刷新前请停止旧 Agent。资料改变时会生成新目录，请复制新路径。修改附件范围前请先备份草稿并结束交接。</p>}
                {!t.syncRun && !waiting && isOwner && t.status==="ready" && project.execution && <><Resources key={id+":"+project.execution.version+":"+t.kitRevision} previous={t.execution} lane={kind} agent={agentID} profile={project.execution} busy={!!busy} refresh={keys=>act({action:"refresh-kit",id,version:versions.length,resourceKeys:keys,executionVersion:project.execution?.version})}/>
                <p>重新检索项目记忆和同一需求下已验收的文档。资料变化后，请重新复制交接提示词。历史版本保留原依据。</p></>}{!waiting&&<PacketPreview onGrant={()=>choosePane("task")} key={handoffURL+":"+t.kitRevision} url={handoffURL} zip={!t.fileRun&&(isOwner||manager)&&t.status==="ready"&&sel===versions.length-1} stale={(t.execution?.version||0)!==(project.execution?.version||0)}/>}</details>
                </div>
                <div className="task-pane" hidden={pane!=="record"}>
                {pane==="record"&&isOwner&&!waiting&&<WorkLog key={id+versions.length+t.fileRun} api={api} id={id}/>}
                {pane==="record"&&<DeliveryTimeline events={t.events}/>}
                </div>
              </article>
              {v?.memory && <><aside className="pinned-evidence" hidden={!pinned}><button onClick={()=>setPinned(false)}>收起依据</button><h3>{v.mode==="offline"?"本版导入时的交接依据":"本版发送给 Agent 的依据"}</h3>{Object.entries(v.memory).map(([role, items]) => <section key={role}><h4>{role} · {items?.length || 0} 条资料</h4><Sources items={items || []}/></section>)}</aside>
              <dialog className="evidence-dialog" ref={evidenceDialog} aria-label="本版依据"><button onClick={()=>evidenceDialog.current?.close()}>返回正文</button><h3>{v.mode==="offline"?"本版导入时的交接依据":"本版发送给 Agent 的依据"}</h3>{Object.entries(v.memory).map(([role, items]) => <section key={role}><h4>{role} · {items?.length || 0} 条资料</h4><Sources items={items || []}/></section>)}</dialog></>}
              </div>
            );
          })}
        </div>}
      </section></>}</>}
    </WorkspaceFrame>
  );
}
