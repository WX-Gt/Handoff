import {useEffect,useRef,useState} from "react";
import {desktop} from "./desktop";
import {workspace} from "./workspace";
import {sessionFetch} from "./session";

import type {Project} from "./Projects";

type Change={path:string;code:string;blocked:boolean};
type State={suggestedRoot?:string;root:string;ready:boolean;repo:string;branch:string;head:string;stamp:string;other:boolean;identity:boolean;files:Change[];login?:string;notice?:string;diff?:string};
const staged=(f:Change)=>f.code[0]!==" "&&f.code[0]!=="?";
const label=(f:Change)=>f.blocked?"受保护":f.code==="??"?"新增":f.code.includes("D")?"删除":f.code.includes("A")?"新增":"修改";
const repoName=(repo:string)=>repo.replace("https://github.com/","").replace(/\.git$/,"");

export function GitPanel({project,bind,close}:{project:Project;bind?:(repo:string)=>Promise<void>;close:()=>void}){
 const dialog=useRef<HTMLDialogElement>(null);
 const [s,set]=useState<State>();
 const [folder,setFolder]=useState("");
 const [path,setPath]=useState("");
 const [settings,showSettings]=useState(false);
 const confirmBox=useRef<HTMLDialogElement>(null);
 const [confirmation,ask]=useState<{title:string;target:string;description:string;action:string;params?:Record<string,unknown>}>();
 useEffect(()=>{if(confirmation)confirmBox.current?.showModal()},[confirmation]);
 const [url,setURL]=useState(project.execution?.repo||"");
 const [name,setName]=useState(/^[\w.-]+$/.test(project.name)?project.name:"");
 const [login,setLogin]=useState("");
 const [author,setAuthor]=useState(""),[email,setEmail]=useState("");
 const [message,setMessage]=useState("");
 const [selected,choose]=useState<string[]>([]);
 const [busy,working]=useState("");
 const lock=useRef(false);
 const [note,tell]=useState(""),[error,fail]=useState("");
 const [create,setCreate]=useState(true);
 const files=s?.files||[],index=files.filter(staged);
 const available=files.filter(f=>!f.blocked&&f.code[1]!==" ");
 const ready=s?.ready;
 async function act(action:string,params:Record<string,unknown>={}){
  if(lock.current)return;
  if(action==="account")setLogin("");
  lock.current=true;working(action);fail("");tell("");
  try{
   if(action==="share"&&s&&bind){
    await bind(s.repo);
    tell("项目交接地址已更新。已有任务需刷新交接依据。");
    return;
   }
   const r=await sessionFetch("/api/git",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({projectID:project.id,action,stamp:s?.stamp,repo:s?.repo,...params})});
   const next=await r.json();
   if(!r.ok)throw Error(next.error||"操作未完成，请刷新");
   if(next.cancelled)return;
   if(next.root!==s?.root){
    showSettings(false);setAuthor("");setEmail("");setMessage("");setLogin("");setPath("");
   }
   set(next);choose([]);tell(next.notice||"");
   if(next.suggestedRoot)setPath(next.suggestedRoot);
   if(next.login||!next.root)setLogin(next.login||"");
   if(action==="commit")setMessage("");
   if(action==="disconnect"){setPath("");setAuthor("");setEmail("");setMessage("")}
  }catch(e){fail((e as Error).message)}
  finally{lock.current=false;working("")}
 }
 useEffect(()=>{
  dialog.current?.showModal();void act("status");
  if(desktop)workspace("status",project.id).then(x=>{if(x.root&&!x.invalid)setFolder(x.root)}).catch(()=>{});
 },[]);
 function push(snapshot=false){
  if(!s)return;
  const target=snapshot?"handoff/"+s.head:s.branch;
  ask({title:snapshot?"发布交接版本":"推送提交",action:snapshot?"snapshot":"push",target:repoName(s.repo)+"  ·  "+target,description:"将推送 "+s.head.slice(0,12)+" 及此前的提交历史。请确认仓库可见范围，检查历史文件中是否有密钥或个人资料。未提交的改动不会上传。"});
 }
 const repoField=<label>GitHub HTTPS 地址<input placeholder="https://github.com/owner/project.git" value={url} onChange={e=>setURL(e.target.value)}/></label>;
 return <dialog aria-label="Git 代码管理" className="pc-panel git-panel" ref={dialog} onClose={close} onCancel={e=>{if(busy)e.preventDefault()}}>
  <header>
   <div className="pr-inline"><small>{project.name}　/　本机工作区</small><button disabled={!!busy} onClick={close}>关闭</button></div>
   <div className="pr-inline"><h2>Git 代码管理</h2>{s?.root&&<button disabled={!!busy} onClick={()=>act("status")}>刷新</button>}</div>
   {busy&&<small role="status">{busy==="connect"?"请在文件夹选择器中选择项目目录…":"正在处理…"}</small>}
   {note&&<small role="status">{note}</small>}
   {error&&<div role="alert">{error} {!s?.root&&<button disabled={!!busy} onClick={()=>act("disconnect")}>清除目录记录</button>}</div>}
  </header>
  <fieldset disabled={!!busy}>
   {!s?.root?<section>
    <h3>连接项目目录</h3>
    <small>选择可信的项目根目录，之后打开此项目的 Git 面板会自动连接。克隆仓库时请选择空文件夹。</small>
    {folder&&!s?.suggestedRoot&&!path&&<small className="git-path">将从本机工作区打开选择器，连接需另行确认 · {folder}</small>}
    {s?.suggestedRoot&&<div className="git-trust"><small>上次使用的目录</small><div className="git-path">{s.suggestedRoot}</div></div>}
    {project.execution?.repo&&<small>项目仓库 · {repoName(project.execution.repo)}</small>}
    <div className="git-row">
     <button className="primary" onClick={()=>act("connect",{root:path||folder})}>选择文件夹并连接</button>
     {s?.suggestedRoot&&<button onClick={()=>act("disconnect")}>移除记录</button>}
    </div>
    <details><summary>输入起始路径</summary>
     <label>本机目录<input placeholder="例如 E:\Projects\Demo" value={path} onChange={e=>setPath(e.target.value)}/></label>
     <small>点击「选择文件夹并连接」可在系统选择器中核对目录。</small>
    </details>
    <small>信任仅限本机当前账号和项目。连接不会上传文件，Git 操作可能运行仓库钩子。</small>
   </section>:<>
    <div className="pr-inline"><span className="git-path">{s.root}</span><button aria-expanded={settings} onClick={()=>showSettings(!settings)}>目录设置</button></div>
    {settings&&<section className="git-trust" aria-label="受信任目录">
      <strong>受信任目录</strong>
      <small>本机当前账号会自动连接此目录。更换目录或移除信任后，原有文件和仓库都会保留。</small>
      <div className="git-row"><button onClick={()=>act("connect",{root:s.root})}>更换目录</button>
       <button onClick={()=>act("disconnect")}>移除信任并断开</button></div>
    </section>}
    <div className="pr-inline">
     <span>{login?"GitHub · "+login:"GitHub · 使用本机账号"}</span>
     <button onClick={()=>act("account")}>{login?"重新核对账号":"读取本机 GitHub 账号"}</button>
    </div>
    {!ready?<section>
     <h3>开始使用 Git</h3>
     <small>已有本地文件时，初始化仅创建 .git 目录，保留现有文件。</small>
     <button className="primary" onClick={()=>act("init")}>初始化本地仓库</button>
     <h3>从 GitHub 克隆</h3>
     {repoField}
     <button disabled={!url.trim()} onClick={()=>ask({title:"克隆仓库",target:url.trim(),description:"将仓库克隆到空目录 "+s.root+"。请确认来源可信。",action:"clone",params:{repo:url.trim()}})}>克隆到此目录</button>
    </section>:<>
     <section className="git-summary">
      <div className="pr-inline"><strong>{s.branch||"游离 HEAD"}</strong><span>{s.head?s.head.slice(0,12):"尚无提交"}</span></div>
      {s.repo?<><a href={s.repo.replace(/\.git$/,"")} target="_blank" rel="noreferrer">{repoName(s.repo)} ↗</a>
        <div className="git-row">
         <button disabled={!!files.length||!s.branch} onClick={()=>ask({title:"拉取更新",target:repoName(s.repo)+"  ·  "+s.branch,description:"将远端提交快进合并到本地分支。若分支已分叉，将停止更新。",action:"pull"})}>拉取</button>
         <button className="primary" disabled={!s.head||!s.branch} onClick={()=>push()}>推送提交</button>
        </div>
        {files.length>0&&<small>先处理本地改动再拉取。推送仅包含已提交的版本。</small>}
        <details><summary>换设备接续</summary>
          {s.repo!==project.execution?.repo&&(bind?<button onClick={()=>ask({title:"用于项目交接",target:repoName(s.repo),description:"仓库地址将写入项目配置并提供给项目成员。已有任务需要刷新交接依据。",action:"share"})}>用于项目交接</button>:<small>请项目负责人在项目配置中设置相同的仓库地址。</small>)}
          <small>将当前提交发布到独立交接分支，再把提交号填入「换设备接续」。</small>
          <div className="git-row"><button disabled={!s.head||!s.branch} onClick={()=>push(true)}>发布交接版本</button>
          {s.head&&<button onClick={()=>navigator.clipboard.writeText(s.head).then(()=>tell("提交号已复制"),()=>tell(s.head))}>复制提交号</button>}</div>
        </details>
      </>:s.other?<small>当前 origin 不是单一 GitHub HTTPS 地址。请在本机 Git 核对，工作台不会覆盖原配置。</small>:<>
       <div className="git-row"><button aria-pressed={create} onClick={()=>setCreate(true)}>新建私有仓库</button><button aria-pressed={!create} onClick={()=>setCreate(false)}>关联已有仓库</button></div>
       {create?<>{!login?<small>请先在上方读取本机 GitHub 账号。</small>:<>
        <label>仓库名 · {login} /<input maxLength={100} value={name} placeholder="my-project" onChange={e=>setName(e.target.value)}/></label>
        <button className="primary" disabled={!name} onClick={()=>ask({title:"创建私有仓库",target:login+"/"+name,description:"将在 GitHub 创建私有空仓库，并关联到当前目录。上传代码需要另行确认。",action:"create",params:{login,name}})}>创建私有仓库</button>
       </>}<small>使用 Git Credential Manager 中的账号。创建空仓库后需单独确认推送。</small></>:<>
        {repoField}<button disabled={!url.trim()} onClick={()=>act("bind",{repo:url.trim()})}>关联为 origin</button>
       </>}
      </>}
     </section>
     <section>
      <h3>本地改动 · {files.length}</h3>
      {!files.length?<small>工作目录干净。</small>:<>
       <div className="git-row">
        <button disabled={!available.length} onClick={()=>choose(selected.length?[]:available.slice(0,200).map(f=>f.path))}>{selected.length?"清空选择":available.length>200?"选择前 200 项":"选择可暂存项"}</button>
        <button disabled={!selected.length} onClick={()=>act("stage",{files:selected})}>暂存所选 ({selected.length})</button>
       </div>
       <div className="git-list">{files.map(f=><div key={f.path} className="git-file">
        <label><input type="checkbox" checked={selected.includes(f.path)} disabled={f.blocked||f.code[1]===" "||selected.length>=200&&!selected.includes(f.path)} onChange={e=>choose(e.target.checked?[...selected,f.path]:selected.filter(x=>x!==f.path))}/><span>{f.path}</span></label>
        <small>{label(f)}{staged(f)?f.code[1]===" "?" · 已暂存":" · 部分暂存":""}</small>
        {staged(f)&&<button onClick={()=>act("unstage",{files:[f.path]})}>取消暂存</button>}
       </div>)}</div>
       {files.some(f=>f.blocked)&&<small>受保护路径不会加入暂存，请检查 .gitignore。文件名检查不能识别所有敏感信息。</small>}
      </>}
      {index.length>0&&<>
       <button onClick={()=>act("diff")}>查看暂存差异 ({index.length})</button>
       {s.diff&&<pre>{s.diff}</pre>}
       {!s.identity&&<><small>Git 尚未配置署名。以下信息只用于本次提交，随提交历史公开给仓库读者。</small>
        <div className="ex-pair"><label>署名<input value={author} onChange={e=>setAuthor(e.target.value)}/></label><label>邮箱<input type="email" value={email} onChange={e=>setEmail(e.target.value)}/></label></div></>}
       <label>提交说明<input value={message} placeholder="简述这次修改" onChange={e=>setMessage(e.target.value)}/></label>
       <button className="primary" disabled={!message.trim()||!s.identity&&(!author||!email)} onClick={()=>act("commit",{message,author,email})}>提交暂存的 {index.length} 项</button>
      </>}
     </section>
    </>}
   </>}
  </fieldset>
  <dialog ref={confirmBox} className="git-confirm" aria-labelledby="git-confirm-title" onClose={e=>{e.stopPropagation();ask(undefined)}}>
   {confirmation&&<>
    <h3 id="git-confirm-title">{confirmation.title}</h3>
    <strong>{confirmation.target}</strong>
    <p>{confirmation.description}</p>
    <div className="git-row"><button onClick={()=>confirmBox.current?.close()}>取消</button>
     <button className="primary" onClick={()=>{confirmBox.current?.close();void act(confirmation.action,confirmation.params)}}>确认{confirmation.title}</button></div>
   </>}
  </dialog>
 </dialog>
}
