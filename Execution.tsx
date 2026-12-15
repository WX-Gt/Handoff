import {useEffect,useRef,useState} from "react";
import {createPortal} from "react-dom";
import type {Project} from "./Projects";
import {sessionFetch} from "./session";
import {desktop} from "./desktop";
import {Discovery,SyncDirectory,mergeProfile} from "./Discovery";

export type Resource={kind:"source"|"reference"|"access";path:string;note:string;agent:string;lane:string;write?:boolean;hash?:string;size?:number};
type DraftResource=Resource & {file?:File};
const names={
  root:"本机工作目录",repo:"Git 仓库地址",branch:"分支",base:"基线版本",
  stack:"技术栈与依赖",setup:"环境初始化",build:"构建命令",start:"启动命令",test:"测试命令",
  services:"服务地址与接口说明",login:"登录与授权方式",rules:"Agent 执行规则"
};
type Key=keyof typeof names;
export type Profile=Record<Key,string>&{version:number;resources:Resource[]};
type Draft=Omit<Profile,"resources">&{resources:DraftResource[]};
type Save=(profile:Profile,uploads:Record<string,string>,architecture?:string,revision?:number)=>Promise<void>;
const kindLabel={source:"源码",reference:"参考资料",access:"凭证引用"};
const resourceKey=(r:Resource)=>r.kind+":"+r.path;
const lanes={frontend:"前端开发",backend:"后端开发",document:"研发评估文档"};
const agents={codex:"Codex",claude:"Claude Code",external:"外部 Agent"};

export function ConfigPanel({profile,project,name,manager,save,close}:{profile:Profile;project:Project;name:string;manager:boolean;save:Save;close:()=>void}){
  const ref=useRef<HTMLDialogElement>(null);
  const [d,set]=useState<Draft>(profile);
  const [arch,setArch]=useState<{value:string;revision:number}>();
  const [busy,setBusy]=useState(false);
  const [error,setError]=useState("");
  useEffect(()=>{ref.current?.showModal()},[]);
  const update=(i:number,change:Partial<DraftResource>)=>set({...d,resources:d.resources.map((item,j)=>i===j?{...item,...change}:item)});
  const add=(kind:Resource["kind"])=>set({...d,resources:[...d.resources,{kind,path:"",note:"",lane:"",agent:""}]});
  function attachMany(files:File[]){
    if(!files.length)return;
    const resources=d.resources.slice();
    const selected=new Set<string>();
    for(const file of files){
      const name=file.name.toLowerCase();
      const match=resources.filter(r=>r.kind!=="access"&&r.path.split("/").pop()?.toLowerCase()===name);
      if(match.length>1||selected.has(name)){setError("存在同名文件，请分别在对应路径选择附件。");return}
      selected.add(name);
      if(match.length){
        const i=resources.indexOf(match[0]);
        resources[i]={...match[0],file,hash:undefined,size:undefined};
      }else{
        const source=/\.(tsx?|jsx?|go|css|html|rs|java|vue|cs)$/i.test(file.name);
        resources.push({file,path:file.name,note:"",kind:source?"source":"reference",agent:"",lane:""});
      }
    }
    if(resources.length>64){setError("最多配置 64 项资源。");return}
    setError("");set({...d,resources});
  }
  function input(k:Key,hint:string,lines=1){
    const attrs={value:d[k],placeholder:hint,maxLength:lines===1?500:4000,onChange:(e:React.ChangeEvent<HTMLInputElement|HTMLTextAreaElement>)=>set({...d,[k]:e.target.value})};
    return <label>{names[k]}{lines===1?<input {...attrs}/>:<textarea {...attrs} rows={lines}/>}</label>
  }
  async function submit(){
    if(!manager||busy)return;
    setBusy(true);setError("");
    try{
      const uploads:Record<string,string>=Object.create(null);
      let size=0;
      for(const r of d.resources){
        if(!r.file)continue;
        size+=r.file.size;
        if(!r.file.size||r.file.size>512*1024||size>4*1024*1024)throw Error("附件需为非空文本，每份不超过 512 KiB，合计不超过 4 MiB。");
        try{uploads[r.path.trim()]=new TextDecoder("utf-8",{fatal:true,ignoreBOM:true}).decode(await r.file.arrayBuffer())}
        catch{throw Error("无法读取 "+r.file.name+"，请选择 UTF-8 文本")}
      }
      const resources=d.resources.map(({file,...r})=>({...r,path:r.path.trim(),note:r.note.trim()}));
      await save({...d,resources},uploads,arch?.value,arch?.revision);close();
    }catch(e){setError((e as Error).message)}
    finally{setBusy(false)}
  }
  return <dialog ref={ref} className="pc-panel ex-config" aria-label="项目配置" onClose={close} onCancel={e=>{if(busy)e.preventDefault()}}>
    <header><div className="pr-inline"><small>{name}　/　{d.version?"配置 v"+d.version:"初始配置"}</small><button disabled={busy} onClick={close}>关闭</button></div><h2>项目配置</h2></header>
    <form onSubmit={e=>{e.preventDefault();submit()}}>
      {(manager||desktop)&&<Discovery id={project.id} disabled={busy} architecture={project.architecture} apply={manager?(f,include)=>{
          if(busy)return;
          set(mergeProfile(d,f.profile));
          setArch(include?{value:f.architecture,revision:project.revision}:undefined)
        }:undefined}/>}
      {!manager&&<p>仅项目负责人可编辑共享配置。</p>}
      <fieldset disabled={!manager||busy}>
        <div className="scan-status">{d.stack||"尚未设置技术栈"} · {d.resources.filter(r=>r.kind!=="access").length} 个文件 · {d.resources.filter(r=>r.kind==="access").length} 项凭证引用</div>
        {arch&&<label>保存时更新项目架构<textarea rows={4} required value={arch.value} onChange={e=>setArch({...arch,value:e.target.value})}/><button type="button" onClick={()=>setArch(undefined)}>保留原架构</button></label>}
        <details className="simple-options"><summary>代码同步 · GitHub</summary>
        {input("repo","https://github.com/账号/仓库.git")}
        <small>填入与本机 origin 一致的 GitHub HTTPS 地址。两台设备各自使用本机 Git 登录，无需填写令牌。保存后在任务的「换设备接续」生成同步命令。已有任务需刷新交接依据。</small>
        <div className="ex-pair">{input("branch","如 main")}{input("base","提交哈希或标签")}</div>
        </details>
        <details className="simple-options"><summary>高级设置</summary>
        {input("root","如 E:\\Handoff，仅用于本机交接说明")}
        <details><summary>开发环境与验证命令</summary>
          {input("stack","操作系统、运行时、依赖版本",2)}
          {input("setup","安装依赖，准备隔离数据",2)}
          {input("build","构建前端与后端",2)}{input("start","本机启动步骤",2)}{input("test","运行测试、复核结果",2)}
        </details>
        <details><summary>服务、登录与执行规则</summary>
          {input("services","测试服务地址、接口路径、文档入口",3)}
          {input("login","授权渠道与测试账号角色。请勿填写密码或令牌。",2)}
          {input("rules","允许的修改、禁止的操作、交付边界",3)}
        </details>
        <h3>文件与执行账号</h3>
        <p>文件路径以项目根目录为基准，使用 / 分隔。仅手动附上的 UTF-8 文本会保存在本项目并进入匹配任务的离线包。单份 ≤ 512 KiB，合计 ≤ 4 MiB。</p>
        <p>凭证仅填环境变量名和账号用途，真实值由执行环境单独提供。请核对附件不含密钥和个人资料。</p>
        {manager&&<><label className="ex-upload">批量选择文件<input type="file" multiple aria-label="批量选择文件" onChange={e=>{attachMany(Array.from(e.target.files||[]));e.target.value=""}}/></label>
          <small>按文件名匹配已有条目。新文件默认所有任务可用，保存前请核对路径和适用范围。</small></>}
        {d.resources.map((r,i)=><div className="ex-row" key={i}>
          <div className="pr-inline"><small>{i+1}　/　{kindLabel[r.kind]}</small><button type="button" onClick={()=>set({...d,resources:d.resources.filter((_,j)=>j!==i)})}>移除</button></div>
          <input required aria-label={r.kind==="access"?"凭证变量名":"相对路径"} value={r.path} placeholder={r.kind==="access"?"TEST_USER_TOKEN":"src/Example.tsx"} onChange={e=>update(i,{path:e.target.value})}/>
          <input required={r.kind==="access"} aria-label="资源说明" value={r.note} placeholder={r.kind==="access"?"账号别名和授权用途，如 QA 只读账号":"文件用途"} onChange={e=>update(i,{note:e.target.value})}/>
          <div className="ex-pair">
            <select aria-label="适用任务" value={r.lane} onChange={e=>update(i,{lane:e.target.value})}><option value="">所有任务</option>{Object.entries(lanes).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select>
            {r.agent&&<small>原有范围 · {agents[r.agent as keyof typeof agents]}（保留限制）</small>}
          </div>
          {r.kind==="source"&&<label><input type="checkbox" checked={!!r.write} onChange={e=>update(i,{write:e.target.checked})}/> 允许修改此文件</label>}
          {r.kind!=="access"&&<div className="pr-inline">
            <label className="ex-upload">{r.file||r.hash?"替换附件":"附上文件"}<input type="file" aria-label="选择附件" onChange={e=>{
              const f=e.target.files?.[0];e.target.value="";
              if(f)update(i,{file:f,path:r.path||f.name,hash:undefined,size:undefined});
            }}/></label>
            {r.file||r.hash?<><small>{r.file?.name||"已附快照"} · {r.file?.size||r.size} B</small><button type="button" onClick={()=>update(i,{file:undefined,hash:undefined,size:undefined})}>取消附带</button></>:<small>仅记录路径</small>}
          </div>}
        </div>)}
        <div className="ex-add">{(["source","reference","access"] as const).map(k=><button key={k} type="button" onClick={()=>add(k)}>＋ {kindLabel[k]}</button>)}</div>
        </details>
        {manager&&<SyncDirectory profile={profile} architecture={project.architecture}/>}
      </fieldset>
      {manager&&<footer>{error&&<p role="alert">{error}</p>}<button className="primary" disabled={busy}>{busy?"正在保存…":"保存项目配置"}</button></footer>}
    </form>
  </dialog>
}

function recommended(rows:Resource[],query:string){
  const text=query.toLowerCase();
  const terms=new Set(text.match(/[a-z0-9_]{3,}|[\u4e00-\u9fff]{2}/g)||[]);
  return rows.filter(r=>r.kind!=="access").map(r=>{
    const desc=(r.path+" "+r.note).toLowerCase();
    const score=(r.lane?2:0)+(r.agent?1:0)+(/readme\.md$/i.test(r.path)?1:0)
      +[...terms].filter(t=>desc.includes(t)).length*3+(text.includes(r.path.split("/").pop()!.toLowerCase())?20:0);
    return {key:resourceKey(r),score};
  }).sort((a,b)=>b.score-a.score).slice(0,6).map(x=>x.key);
}

export function Resources({profile,lane,agent,previous,refresh,busy,query="",memory=[]}:{
  query?:string;memory?:string[];
  profile:Profile;lane:string;agent:string;previous?:Profile;refresh?:(keys:string[])=>void;busy?:boolean
}){
  const matching=profile.resources.filter(r=>(!r.lane||r.lane===lane)&&(!r.agent||r.agent===agent));
  const [custom,pick]=useState<string[]|undefined>(()=>previous?matching.filter(r=>previous.resources.some(item=>resourceKey(item)===resourceKey(r))).map(resourceKey):undefined);
  const chosen=custom??recommended(matching,query);
  const refs=chosen.filter(k=>k.startsWith("access:")).length;
  return <>
    {!refresh&&<div className="match-line" aria-live="polite">{lanes[lane as keyof typeof lanes]} · {chosen.length-refs} 个文件 · {memory.length} 段项目依据{refs?" · "+refs+" 项授权引用":""}
      <small>{profile.stack||profile.start||profile.build?"已继承执行环境":"未配置执行环境"} · 认领时检索任务记忆</small></div>}
    <details className="ex-selection">
      <summary>{refresh?"执行环境与资源":"查看交接内容"} · 已选 {chosen.length} / {matching.length}</summary>
      <div>
        {memory.map((m,i)=><p key={i}>{m.slice(0,180)}{m.length>180?"…":""}</p>)}
        {Object.entries(names).map(([key,label])=>profile[key as Key]&&<p key={key}><small>{label}</small>{profile[key as Key]}</p>)}
        {!matching.length&&<p>没有匹配的资源，可在「项目配置」中添加。</p>}
        {matching.map(r=>{
          const k=resourceKey(r);
          return <label key={k}><input type="checkbox" name="resourceKey" value={k} checked={chosen.includes(k)} onChange={e=>pick(e.target.checked?[...chosen,k]:chosen.filter(x=>x!==k))}/>
            <span>{r.path}<small>{r.kind==="access"?"凭证引用":r.write?"可修改":"只读"}{r.hash?" · ZIP 附件":""}　{r.note}</small></span></label>
        })}
        {!refresh&&custom&&<button type="button" onClick={()=>pick(undefined)}>恢复自动推荐</button>}
        <small>本机目录只写入本机交接文档。选中的凭证仅包含变量名和用途。{refresh&&"选择后点击「刷新交接依据」生效。"}</small>
      </div>
    </details>
    {refresh&&<button type="button" disabled={busy} onClick={()=>refresh(chosen)}>{busy?"正在获取资料…":"刷新交接依据"}</button>}
  </>
}

type Preview={files:{name:string;text:string}[];warnings:string[];stamp:string};
export function PacketPreview({url,zip,stale,onGrant}:{onGrant:()=>void;url:string;zip:boolean;stale:boolean}){
  const [visible,show]=useState(false);
  return <><button className="evidence-toggle" type="button" onClick={()=>show(true)}>预览与离线导出</button>
    {stale&&<p role="status">项目配置已更新，请在「交接依据」核对资源并刷新。</p>}
    {visible&&createPortal(<PreviewPanel onGrant={onGrant} url={url} zip={zip} close={()=>show(false)}/>,document.querySelector(".hf-shell .ws-body")!)}
  </>
}

function PreviewPanel({url,zip,close,onGrant}:{onGrant:()=>void;url:string;zip:boolean;close:()=>void}){
  const dialog=useRef<HTMLDialogElement>(null);
  const [mode,setMode]=useState("local");
  const [full,setFull]=useState(false);
  const [data,set]=useState<Preview>();
  const [file,select]=useState(0);
  const [error,setError]=useState("");
  const [retry,refresh]=useState(0);
  const path=url+"&mode="+mode+(full&&mode!=="zip"?"&full=1":"");
  useEffect(()=>{dialog.current?.showModal()},[]);
  useEffect(()=>{
    let live=true;
    set(undefined);setError("");select(0);
    sessionFetch(path+"&preview=1").then(async r=>{
      if(!r.ok)throw Error(await r.text());
      const result=await r.json();
      if(live)set(result);
    }).catch(e=>{if(live)setError(e.message)});
    return ()=>{live=false};
  },[path,retry]);
  return <dialog className="pc-panel ex-preview" ref={dialog} aria-label="预览交接包" onClose={close}>
    <header><div className="pr-inline"><small>HANDOFF　/　交接包</small><button onClick={close}>关闭</button></div>
      <h2>预览交接包</h2>
      <div className="ex-modes">{Object.entries({local:"本机执行",remote:"跨设备",zip:"离线 ZIP"}).map(([k,v])=>
        <button key={k} aria-pressed={mode===k} disabled={k==="zip"&&!zip} onClick={()=>{if(mode!==k){set(undefined);setMode(k)}}}>{v}</button>)}</div>
    </header>
    <section>
      {mode!=="zip"&&<label><input type="checkbox" checked={full} onChange={e=>{set(undefined);setFull(e.target.checked)}}/> 展开完整依据与修订记录</label>}
      <p>{mode==="local"?"含本机工作目录。确认接收方可访问同一工作区。":mode==="remote"?"按仓库、分支和基线交接，接收方需自行获取代码。":"包含文档与已附上的选定文件，下载前请逐项核对。"}</p>
      {!zip&&<small>仅任务或项目负责人可为待执行的最新版本制作离线包。</small>}
      {error?<p role="alert">{error} <button onClick={()=>refresh(retry+1)}>重新预览</button></p>:!data?<p role="status">正在生成预览…</p>:<>
        {!!data.warnings.length&&<ul>{data.warnings.map(w=><li key={w}>{w}</li>)}</ul>}
        {mode==="zip"&&<label>文件清单 · {data.files.length} 项<select value={file} onChange={e=>select(Number(e.target.value))}>
          {data.files.map((f,i)=><option value={i} key={f.name}>{f.name}</option>)}</select></label>}
        <pre aria-label="导出原文">{data.files[file]?.text}</pre>
        <small>请核对原文、历史资料与附件，确认没有个人凭证。需要在线接入时，由负责人在任务详情的「智能体访问凭证」中另行授权。</small>
        <div className="pc-actions">
          {document.getElementById("task-grant")&&<button onClick={()=>{
            dialog.current?.close();
            const grant=document.getElementById("task-grant") as HTMLDetailsElement|null;
            onGrant();
            if(grant)requestAnimationFrame(()=>{const parent=grant.parentElement?.closest("details");if(parent)parent.open=true;grant.open=true;grant.scrollIntoView({block:"center"});grant.querySelector("summary")?.focus({preventScroll:true})})
          }}>单独授权</button>}
          <a className="download" href={path+"&stamp="+data.stamp} download>{mode==="zip"?"下载离线交接包":"下载 Markdown"}</a>
        </div>
      </>}
    </section>
  </dialog>
}
