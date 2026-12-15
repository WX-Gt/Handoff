import {useEffect,useRef,useState} from "react";
import {phases,type Project} from "./Projects";
import {Diff} from "./VersionDiff";
import {ReadingView} from "./ReadingView";

const labels={goal:"项目目标",architecture:"总体架构",...phases,memory:"项目记忆",task:"下一阶段任务"};
type Field=keyof typeof labels;
const fields=Object.keys(labels) as Field[];
type Change={
  id:string;field:Field;title:string;reason:string;content:string;before:string;final?:string;
  task:string;version:number;base:number;author:string;at:string;state:"pending"|"accepted"|"rejected";
  reviewer?:string;reviewedAt?:string;
};
type Log={changes:Change[];versions:{revision:number;at:string;editor:string;note:string;changeId?:string}[]};
type Row={id:string;title:string;owner:string;status:string;versionCount?:number};
export type ChangeView={page:"list"|"history"|"compose";task?:string;area?:string};
const when=(at?:string)=>at?new Date(at).toLocaleString("zh-CN"):"";
const relevant=(area:string|undefined,field:string)=>area==="roadmap"?["now","next","later","task"].includes(field):area==="architecture"?field===area:true;
export function pendingCount(p:Project,area?:string){
  return Object.entries(p.pending||{}).reduce((n,[field,total])=>n+(relevant(area,field)?total:0),0);
}


type Props={
  project:Project;me:string;view:ChangeView;tasks:Row[];
  api:<T>(path:string,body?:unknown)=>Promise<T>;refresh:()=>Promise<void>;
  close:()=>void;open:(id:string)=>void;draft:(title:string,content:string)=>void;
};
export function ProjectChanges({project:p,me,view,tasks,api,refresh,close,open,draft}:Props){
  const ref=useRef<HTMLDialogElement>(null);
  const [log,setLog]=useState<Log>();
  const [page,setPage]=useState(view.page);
  const [area,setArea]=useState(view.area);
  const [picked,pick]=useState("");
  const [error,setError]=useState("");
  const [busy,setBusy]=useState(false);
  const [message,setMessage]=useState("");
  const manager=(p.manager||p.creator)===me;
  const source=tasks.filter(t=>t.status==="delivered"&&(manager||t.owner===me));
  const [task,setTask]=useState(view.task||source[0]?.id||"");
  const [field,setField]=useState<Field>("memory");

  const [title,setTitle]=useState("");
  const [content,setContent]=useState("");
  const [reason,setReason]=useState("");
  const path="/api/changes?projectId="+encodeURIComponent(p.id);
  const [reload,setReload]=useState(0);
  const [restore,setRestore]=useState<number>();
  const [historical,setHistorical]=useState<Project>();
  const [confirmed,setConfirmed]=useState(false);
  const selected=log?.changes.find(c=>c.id===picked);
  const pending=log?.changes.filter(c=>c.state==="pending"&&relevant(area,c.field))||[];
  const processed=log?.changes.filter(c=>c.state!=="pending")||[];
  const taskName=(id:string)=>tasks.find(t=>t.id===id)?.title||"原任务";
  useEffect(()=>{ref.current?.showModal()},[]);
  useEffect(()=>{
    let live=true;
    api<Log>(path).then(result=>{if(live)setLog(result)}).catch(e=>{if(live)setError(e.message)});
    return ()=>{live=false};
  },[p,path,reload]);
  useEffect(()=>{
    setConfirmed(false);setHistorical(undefined);
    if(!restore)return;
    let live=true;
    api<Project>(path+"&revision="+restore).then(d=>{if(live)setHistorical(d)}).catch(e=>{if(live)setError(e.message)});
    return ()=>{live=false};
  },[restore,path,p.revision]);
  useEffect(()=>{ref.current?.scrollTo(0,0)},[page,picked,restore]);
  function go(next:ChangeView["page"],id=""){
    setPage(next);pick(id);setRestore(undefined);setError("");setMessage("");
  }
  async function send(action:string,values:object){
    if(busy)return;
    setBusy(true);setError("");setMessage("");
    try{
      const result=await api<{id:string}>(path,{action,revision:p.revision,...values});
      const created=action==="propose"||action==="generate";
      await refresh();
      setReload(n=>n+1);
      go(action==="rollback"?"history":"list",created?result.id:action==="accept"&&selected?.field==="task"?picked:"");
      setArea(undefined);
      if(created){setTitle("");setContent("");setReason("")}
      setMessage(created?"已提交，等待项目负责人确认。":action==="rollback"?"已恢复规划，原有版本仍可查阅。":action==="reject"?"提议已拒绝，规划保持不变。":selected?.field==="task"?"已保存任务草稿，仍需手动发布。":"已采纳并保存新版本。");
    }catch(e){setError((e as Error).message)}
    finally{setBusy(false)}
  }
  const card=(c:Change)=><button key={c.id} className="pc-item" onClick={()=>go("list",c.id)}>
    <small>{labels[c.field]} · {c.author} · {when(c.at)}</small>
    <span>{c.title||taskName(c.task)}</span>
    <small>{c.state==="pending"?c.base!==p.revision?"需核对新版":"待确认":c.state==="accepted"?"已采纳":"已拒绝"}　→</small>
  </button>;
  return <dialog className="pc-panel" ref={ref} aria-label="项目变更" onCancel={e=>{if(busy)e.preventDefault()}} onClose={close}>
    <header><div className="pr-inline"><small>{p.name}　/　当前 v{p.revision}</small>
      <button disabled={busy} onClick={()=>ref.current?.close()}>关闭</button></div>
      <h2>{page==="compose"?"发起变更提议":page==="history"?"版本历史":selected?"审阅提议":"变更提议"}</h2>
    </header>
    <fieldset disabled={busy}>
      {message&&<p role="status">{message}</p>}
      {page==="compose"?<>
        <button onClick={()=>go("list")}>← 返回提议</button>
        {!source.length?<p>先验收一项交付，再由项目或任务负责人提交建议。</p>:
        <form onSubmit={e=>{e.preventDefault();send("propose",{task,field,title,reason,content})}}>
          <label>已验收交付<select value={task} onChange={e=>setTask(e.target.value)}>{source.map(t=><option key={t.id} value={t.id}>{t.title} · v{t.versionCount}</option>)}</select></label>
          <label>提议栏目<select value={field} onChange={e=>setField(e.target.value as Field)}>{fields.map(k=><option value={k} key={k}>{labels[k]}</option>)}</select></label>
            <label>提议标题<input value={title} maxLength={160} required={field==="task"} onChange={e=>setTitle(e.target.value)}/></label>
            <label>{field==="task"?"草稿验收标准":"新增内容（Markdown）"}<textarea required rows={6} maxLength={field==="task"?4000:8000} value={content} onChange={e=>setContent(e.target.value)}/></label>
            <label>变更理由<textarea required rows={3} maxLength={1000} value={reason} onChange={e=>setReason(e.target.value)}/></label>
          <button className="primary">{busy?"处理中…":"提交提议"}</button>
        </form>}
      </>:page==="history"?<>
        {restore?<><button onClick={()=>setRestore(undefined)}>← 全部版本</button>
          <h3>当前 v{p.revision} → 历史 v{restore}</h3>
          {historical&&<>
            {fields.map(k=>k==="task"||p[k]===historical[k]?null:<section key={k}><h4>{labels[k]}</h4><Diff before={p[k]} after={historical[k]}/></section>)}
            {!fields.some(k=>k!=="task"&&p[k]!==historical[k])?<p>两个版本的规划内容相同。</p>:manager&&<>
              <p>仅恢复目标、架构、路线与项目记忆。项目名称、权限、任务和交付记录保持不变。</p>
              {confirmed?<button className="primary" onClick={()=>send("rollback",{target:restore})}>确认恢复并生成新版本</button>:<button onClick={()=>setConfirmed(true)}>恢复到 v{restore}</button>}
            </>}
          </>}
        </>:<>
          <p>选择历史版本可与当前规划逐行对比。恢复操作会新增版本。</p>
          {log?.versions.map(v=><div className="pc-record" key={v.revision}>
            <div>v{v.revision}　{v.note}<small>{v.editor}　{when(v.at)}</small></div>
            {v.changeId&&<button onClick={()=>go("list",v.changeId)}>来源提议</button>}
            {v.revision!==p.revision?<button onClick={()=>setRestore(v.revision)}>对比 v{v.revision}</button>:<small>当前</small>}
          </div>)}
        </>}
      </>:selected?<Review key={selected.id+":"+p.revision+selected.state} c={selected} p={p} manager={manager} back={()=>go("list")} task={taskName(selected.task)} open={open} draft={draft} send={send}/>:<>
        <div className="pr-inline"><h3>待确认 · {pending.length}</h3><button onClick={()=>go("compose")}>＋ 发起提议</button></div>
        {area&&<button onClick={()=>setArea(undefined)}>查看全部栏目</button>}
        {pending.map(card)}
        {log&&!pending.length&&<p>暂无待确认的变更。</p>}
        {!!processed.length&&<><h3>处理记录</h3>{processed.map(card)}</>}
      </>}
      {!log&&!error&&<p>正在读取…</p>}
      {error&&<p role="alert">{error}</p>}
    </fieldset>
  </dialog>
}

function Review({c,p,manager,back,task,open,draft,send}:{
  c:Change;p:Project;manager:boolean;back:()=>void;task:string;open:Props["open"];draft:Props["draft"];send:(action:string,values:object)=>void;
}){
  const pending=c.state==="pending";
  const before=pending&&c.field!=="task"?p[c.field]:c.before;
  const next=[before,c.content].filter(Boolean).join("\n\n");
  const [final,setFinal]=useState(c.final||next);
  const [edit,setEdit]=useState(false);
  const [checked,setChecked]=useState(false);
  const stale=pending&&c.base!==p.revision;
  return <>
    <button onClick={back}>← 全部提议</button>
    <h3>{c.title||labels[c.field]}</h3>
    <small>{labels[c.field]} · 基于 v{c.base} · {c.author} · {when(c.at)}</small>
    <p>{c.reason}</p>
    <button className="pc-source" onClick={()=>open(c.task)}>查看交付依据 · {task} v{c.version} ↗</button>
    {stale&&<><p>规划已更新至 v{p.revision}。下方按最新内容重新预览增补，请先核对原始依据。</p>
      <details><summary>查看原提议的基线 v{c.base}</summary><pre>{c.before||"空"}</pre></details></>}
    <h4>{c.field==="task"?"草稿验收标准":"变更对比"}</h4>
    <Diff before={before} after={final}/>
    {edit&&<label>确认后保存的完整内容<textarea rows={10} value={final} maxLength={c.field==="task"?4000:8000} onChange={e=>setFinal(e.target.value)}/></label>}
    <details><summary>预览 Markdown</summary><ReadingView text={final}/></details>
    {c.final&&c.final!==next&&<details><summary>查看原始增补建议</summary><pre>{c.content}</pre></details>}
    {!pending?<><p>{c.state==="accepted"?"已采纳":"已拒绝"} · {c.reviewer} · {when(c.reviewedAt)}</p>
      {manager&&c.field==="task"&&c.state==="accepted"&&<button className="primary" onClick={()=>draft(c.title,final)}>打开发布草稿</button>}</>:
      !manager?<p>等待项目负责人 {p.manager} 确认。</p>:<>
        {stale&&<label><input type="checkbox" checked={checked} onChange={e=>setChecked(e.target.checked)}/> 已核对当前 v{p.revision} 的内容</label>}
        <div className="pc-actions">
          <button onClick={()=>send("reject",{id:c.id})}>拒绝提议</button>
          <button onClick={()=>setEdit(!edit)}>{edit?"收起编辑":"编辑提议"}</button>
          <button className="primary" disabled={stale&&!checked||!final.trim()} onClick={()=>send("accept",{id:c.id,final,reviewedBase:stale?c.base:undefined})}>{c.field==="task"?"采纳为草稿":edit?"编辑后采纳":"采纳提议"}</button>
        </div>
      </>}
  </>
}
