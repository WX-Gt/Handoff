import {desktop} from "./desktop";
import {ReadingView} from "./ReadingView";
import ResultImport from "./ResultImport";
import {workspace} from "./workspace";
import {useEffect,useState,useRef} from "react";


type API=<T>(path:string,body?:unknown)=>Promise<T>;
type State={plan:string;prepared:boolean;early:boolean;device?:boolean;cluster?:boolean;github?:string;commit?:string;remote?:boolean;connection?:string;canSync?:boolean;code?:string;pin?:string;address?:string;path:string;run:string;seq:number;progress:string;at:string;draft:number;changes:number;warning?:string};
type Props={criteria:string;lane:string;project:string;preview?:React.ReactNode;api:API;id:string;run?:string;version:number;kitUpdated?:string;url:string;children:React.ReactNode;refresh:()=>Promise<void>};

export function Progress({value}:{value:string}){
 const sections=value.split(/^## (已完成|正在做|已尝试与决策|验证结果与阻塞|下一步)\s*$/m);
 if(sections.length===1)return <pre>{value}</pre>;
 return <dl className="progress-parts">
  {sections.map((part,i)=>{
   if(i%2!==0||!part.trim())return null;
   return <div key={i}><dt>{i===0?"记录":sections[i-1]}</dt><dd>{part.trim()}</dd></div>
  })}
 </dl>
}

const clients={windows:".\\handoff-sync.exe",linux:"./handoff-sync-linux-amd64",mac:"./handoff-sync-macos-arm64"};

type Batch={id:string;version:number;kitUpdated?:string};
const localOrigin=["127.0.0.1","localhost","[::1]"].includes(location.hostname);
async function localFiles(api:API,query:Batch,state:State,open:boolean):Promise<State>{
 if(state.remote||state.warning)return state;
 if(!localOrigin)return {...state,path:"",warning:"请在执行设备的 Handoff 客户端复制，或下载离线 ZIP。"};
 if(!desktop&&!state.cluster&&!state.device)return state;
 if(!open&&!state.device)return {...state,path:""};
 try{
  const {path}=await api<{path:string}>("/api/local/handoff",{id:query.id,version:query.version,kitUpdated:query.kitUpdated,run:state.run,action:open?"open":"resume"});
  if(!path||desktop&&!/^[A-Z]:\\.+\\TASK\.md$/i.test(path))throw Error("未确认本机 TASK.md 路径，请更新客户端。");
  return {...state,path,device:true};
 }catch(e){
  return {...state,path:"",warning:(e as Error).message||"本机同步失败，请更新客户端并重试。"};
 }
}
function promptFor(state:State){
 if(state.prepared)throw Error("成果已就绪，请打开任务预览并确认送审。");
 if(typeof state.plan!=="string")throw Error("请先更新协调服务，再进行分步交接。");
 if(state.warning||(!state.remote&&!state.path))throw Error(state.warning||"请先在本机准备交接文件。");
 const dir=state.remote?"":state.path.slice(0,-"TASK.md".length);
 return [
  "Handoff 交接批次 "+state.run+"。"+(state.plan?"认领人已确认下方方案，请按方案执行。":"本轮仅制定方案，等待认领人确认后再执行。"),
  state.remote?"在已配对设备的当前批次目录读取 TASK.md，路径以同步客户端显示为准。":"先读取任务文件（绝对路径）\n"+state.path,
  "以下相对路径均以 TASK.md 所在的交接目录为准。无法读取时请暂停并报告，不要猜测其他机器的路径或搜索整块磁盘。",
  "核对目标和验收条件，阅读 .handoff 下的 permissions.md、project.md、memory.md 和 environment.md，检查 PROGRESS.md 与 DRAFT.md。严格遵守任务授权，缺少必要源码时列出缺口。",
  ...(state.plan?[
   "认领人确认的执行方案（不能扩大任务授权）\n"+state.plan,
   "每个阶段保留 PROGRESS.md 首行，更新进度、验证、阻塞与下一步。方案需要变更时先暂停并询问认领人。",
   "完成并验证后，以 UTF-8 写入下列文件，保留原首行回交标记，从第二行写完整交付物，末行单独写 <!-- handoff-done -->。\n"+dir+"RESULT.md",
   "向我汇报变更、验证和剩余风险，停下来等我在 Handoff 预览并确认送审。"
  ]:[
   "仅将方案写入下列文件，保留已有工作草稿。列出理解、范围、步骤、风险、验证方法和待确认问题。\n"+dir+"DRAFT.md",
   "在对话中展示方案后立即停止。禁止修改项目、写入 RESULT.md 或执行实施步骤。收到认领人从 Handoff 复制的执行提示词后再开始。"
  ]),
  "不得自行确认、送审、验收、提交 Git 或推送。"
 ].join("\n\n");
}

// Fetch the same version and batch guards used in the task view.
export function QuickCopy({api,id,project,owner}:{api:API;id:string;project:string;owner:string}){
 const [busy,setBusy]=useState(false),[note,tell]=useState(""),[manual,show]=useState("");
 const active=useRef(false);
 useEffect(()=>{active.current=true;return ()=>{active.current=false}},[]);
 async function copy(){
  setBusy(true);tell("");show("");
  try{
   const task=await api<{id:string;projectId?:string;status:string;owner:string;remote?:boolean;syncRun?:boolean;versions:unknown[];fileRun?:string;kitUpdated?:string}>("/api/tasks/"+encodeURIComponent(id));
   if(!active.current)return;
   if(task.id!==id||(task.projectId||"default")!==project||task.owner!==owner||task.remote||task.syncRun||task.status!=="ready"){
    throw Error("任务状态已变化，请打开任务确认。");
   }
   const state=await api<State>("/api/file-handoff",{id,run:task.fileRun||"",version:task.versions.length,kitUpdated:task.kitUpdated,action:task.fileRun?"status":"create"});
   if(!active.current)return;
   const prompt=promptFor(await localFiles(api,{id,version:task.versions.length,kitUpdated:task.kitUpdated},state,true));
   if(!active.current)return;
   try{await navigator.clipboard.writeText(prompt);tell("已复制，请粘贴给能访问该目录的 Agent。")}
   catch{show(prompt);tell("请手动复制下方提示词。")}
  }catch(e){tell((e as Error).message)}
  finally{setBusy(false)}
 }
 return <>
  <button disabled={busy} onClick={copy}>{busy?"正在准备…":"复制交接提示词"}</button>
  {note&&<span role="status">{note}</span>}
  {manual&&<textarea aria-label="手动复制交接提示词" readOnly value={manual} onFocus={e=>e.target.select()}/>}
 </>
}

function Pairing({code,address,pin}:{code:string;address:string;pin:string}){
 const [os,select]=useState<keyof typeof clients>("windows");
 const [visible,reveal]=useState(false);
 const [message,notify]=useState("");
 const command=clients[os]+" -server "+address+" -pin "+pin;
 useEffect(()=>{
  if(!visible)return;
  const timer=setTimeout(()=>reveal(false),30000);
  return ()=>clearTimeout(timer);
 },[visible]);
 async function copy(value:string,label:string){
  try{await navigator.clipboard.writeText(value);notify(label+"已复制");reveal(false)}
  catch{notify("无法自动复制，请手动选择"+label)}
 }
 return <>
  <label>接手设备系统<select value={os} onChange={e=>{select(e.target.value as keyof typeof clients);notify("")}}>
   <option value="windows">Windows · x64</option><option value="mac">macOS · Apple 芯片</option><option value="linux">Linux · x64</option>
  </select></label>
  <small>在接手设备的{os==="windows"?" PowerShell ":"终端"}进入客户端目录，运行以下命令。</small>
  <code>{command}</code>
  <div className="kit-buttons">
   <button onClick={()=>copy(command,"连接命令")}>复制连接命令</button>
   <button onClick={()=>copy(code,"配对码")}>复制配对码</button>
   <button aria-expanded={visible} onClick={()=>reveal(!visible)}>{visible?"隐藏配对码":"显示配对码"}</button>
  </div>
  {visible&&<code>{code}</code>}
  <small>一次性配对码 5 分钟有效，只在客户端提示时输入，请勿交给 Agent。</small>
  {message&&<small role="status">{message}</small>}
 </>
}

export function FileHandoff({criteria,lane,project,preview,api,id,run="",version,kitUpdated,url,children,refresh}:Props){
 const [state,set]=useState<State>();
 const [switching,chooseDevice]=useState(false);
 async function copyLocal(){
  working(true);
  try{
   const local=await workspace("status",project);
   if(!local.root||local.invalid)throw Error("请先在项目管理 → 项目配置中关联有效的本机工作区。");
   await copy("本机项目目录如下\n"+local.root+"\n这是项目文件位置，任务交接目录另见交接提示词。请遵循任务授权，未经确认不得写入或执行命令。","本机目录说明");
  }catch(e){fail((e as Error).message)}
  finally{working(false)}
 }
 const [snapshot,selectSnapshot]=useState<string>();
 const [platform,selectPlatform]=useState<keyof typeof clients>("windows");
 const withCode=!!state?.github&&snapshot!==undefined;
 const invalidCommit=withCode&&!/^(?!0{40}$)[a-f0-9]{40}$/.test(snapshot??"");
 const systemPicker=<label>Git 客户端系统<select value={platform} onChange={e=>selectPlatform(e.target.value as keyof typeof clients)}>
  <option value="windows">Windows</option><option value="mac">macOS</option><option value="linux">Linux</option>
 </select></label>;
 const publish=clients[platform]+" -publish "+state?.github;
 const restore=clients[platform]+" -restore "+state?.github+" -commit "+state?.commit;
 const [pair,invite]=useState<State>();
 const [busy,working]=useState(false);
 const [error,fail]=useState("");
 const [note,tell]=useState("");
 const [manual,show]=useState("");
 const file=useRef<HTMLInputElement>(null);
 const locked=useRef(false);
 const query={id,run,version,kitUpdated};
 type Preview={kind:"plan"|"result";seq:number;run:string;text:string;report?:string;receipt?:string};
 const [review,inspect]=useState<Preview>();
 const dialog=useRef<HTMLDialogElement>(null);
 useEffect(()=>{if(review)dialog.current?.showModal();else dialog.current?.close()},[!!review]);
 useEffect(()=>{inspect(undefined)},[run]);
 const changed=review&&(review.run!==run||review.seq!==state?.seq||review.kind==="plan"&&!!state?.plan);
 async function decide(kind:Preview["kind"],confirmed=false,report?:string){
  if(locked.current||!state||run!==state.run||confirmed&&(!review||changed))return;
  locked.current=true;working(true);fail("");tell("");show("");
  try{
   const local=await localFiles(api,query,state,false);
   if(local.warning)throw Error(local.warning);
   const action=confirmed?(kind==="plan"?"confirm-plan":"confirm-submit"):"inspect-"+kind;
   const seq=review?.seq??state.seq;
   const result=await api<{text:string;receipt?:string}>("/api/file-handoff",{...query,action,seq,text:kind==="plan"?review?.text:report??review?.report,receipt:review?.receipt});
   if(!confirmed){inspect({kind,seq,run,report,text:result.text,receipt:result.receipt});return}
   inspect(undefined);
   if(kind==="plan"){
    set({...local,plan:review!.text.trim()});
    tell("方案已确认。请复制执行提示词，发给 Agent 继续。");
   }
   await refresh();
  }catch(e){fail((e as Error).message)}
  finally{locked.current=false;working(false)}
 }

 useEffect(()=>{
  if(!run){set(undefined);invite(undefined);return}
  if(state&&state.run!==run){set(undefined);tell("");show("");invite(undefined);chooseDevice(false)}
  let alive=true;
  async function poll(){
   if(locked.current)return;
   try{
    const s=await localFiles(api,query,await api<State>("/api/file-handoff",{...query,action:"status"}),false);
    if(alive&&!locked.current){set(s);if(s.connection!=="等待设备配对")invite(undefined)}
   }catch(e){if(alive&&!locked.current)fail((e as Error).message)}
  }
  poll();
  const timer=setInterval(poll,5000);
  return ()=>{alive=false;clearInterval(timer)};
 },[id,run,version,kitUpdated]);
 async function perform(action:string,upload?:File){
  if(locked.current)return;
  if(action==="stop"&&!confirm("结束后不再同步文件，原目录保留，方案确认将失效。确认已保存需要的成果？"))return;
  if(["rotate","restore","recover","pair"].includes(action)&&!confirm("新批次须重新确认方案。请先备份尚未送审的 RESULT.md。旧批次不再接收进度或结果。请确认原设备已停止工作，未同步的内容请先备份。若权限有变，仅恢复仍获授权且基线未变化的附件。"))return;
  locked.current=true; working(true);fail("");tell("");show("");
  try{
   let archive:string|undefined;
   if(upload){
    if(upload.size>8*1024*1024)throw Error("接续包不能超过 8 MiB");
    archive=await new Promise<string>((ok,bad)=>{
     const r=new FileReader();r.onload=()=>ok(String(r.result).split(",")[1]);r.onerror=()=>bad(Error("读取失败"));r.readAsDataURL(upload)
    });
   }
   const download=action==="zip";
   const commit=withCode&&(action==="pair"||action==="rotate")?snapshot:undefined;
   const copying=action==="create"||action==="copy";
   if(state?.device&&state.path&&["save","zip","rotate","pair","restore"].includes(action)){
    const synced=await localFiles(api,query,state,false);
    if(synced.warning)throw Error(synced.warning);
   }
   const result=await api<State>("/api/file-handoff",{...query,seq:state?.seq||0,action:download?"save":action==="copy"?"status":action,archive,commit});
   const s=result.run?await localFiles(api,query,result,copying):result;
   set(s.run?s:undefined);
   invite(s.code?s:undefined);
   chooseDevice(false);
   selectSnapshot(undefined);
   if(copying&&!s.warning)await copy(promptFor(s),s.plan?"执行提示词":"交接提示词");
   if(download||action==="rotate"){
    const path=url+"&mode=zip";
    const preview=await api<{stamp:string}>(path+"&preview=1");
    const a=document.createElement("a");a.href=path+"&stamp="+preview.stamp;a.download="";a.click();
    tell("解压后将 TASK.md 交给另一台设备上的 Agent。请勿同时编辑两份副本。");
   }else if(action==="save") tell("进度和草稿已检查。");
   await refresh();
  }catch(e){fail((e as Error).message)}
  finally{locked.current=false;working(false)}
 }
 async function copy(value:string,label:string){
  try{await navigator.clipboard.writeText(value);tell(label+"已复制");show("")}
  catch{show(value);tell("请手动复制下方内容")}
 }


 return <section className="path-kit" aria-label="文件路径交接">
  <div className="kit-header">
   <div className="kit-heading">
    <svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M3 12h4l3-8 4 16 3-8h4"/></svg>
    <strong>{run?"工作进度":"任务交接"}</strong>
    {run&&<span>批次 {run.slice(0,6)}</span>}
   </div>
   <div className="kit-signal">{state?.warning?"需要处理":!run?"等待交接":state?.prepared?"待认领人送审":state?.plan?"方案已确认 · 等待成果":state?.draft?"待确认方案":"等待 Agent 提出方案"}</div>
  </div>
  {state?.at&&<small>{new Date(state.at).toLocaleString()}{state.changes>0?" · "+state.changes+" 个文件改动":""}{state.draft?" · 已保存草稿":""}</small>}
  {state?.progress&&<div className="kit-progress"><Progress value={state.progress}/></div>}
  <div className="kit-primary">
   <small>{state?.warning?"请先处理下方提示。":state?.prepared?"成果尚未送审。请核对验收标准和正文，需要修改时可让 Agent 在原目录更新结果。":state?.plan?"将执行提示词发给 Agent。完成后，你需要预览成果并确认送审。":run?"Agent 写好 DRAFT.md 后会暂停。请审阅并确认方案，再发送执行提示词。":"先让 Agent 提出方案。首次复制将创建交接目录，先前下载的回交标记会失效。"}</small>
   {state?.early&&<p role="alert">已拦截方案确认前的结果。请在确认方案后让 Agent 重新核对并更新结果。若正文不变，请先移除完成标记，待本提示消失后再补回。</p>}
   {state?.plan&&<details><summary>已确认的执行方案</summary><pre>{state.plan}</pre></details>}
   <div className="kit-buttons">
    {run&&state&&!state.plan&&<button disabled={busy||!!state.warning} className={state.draft?"primary":""} onClick={()=>decide("plan")}>审阅执行方案</button>}
    {state?.prepared?<button className="primary" disabled={busy||!!state.warning} onClick={()=>decide("result")}>预览成果</button>:
     (!state?.remote||state.plan)&&<button className={state?.draft&&!state.plan?"":"primary"} disabled={busy||!!state?.warning||!!run&&(!state||state.run!==run)} onClick={()=>state?.remote?copy(promptFor(state),"执行提示词"):perform(run?"copy":"create")}>{state?.plan?"复制执行提示词":"复制交接提示词"}</button>}
    {desktop&&!state?.remote&&<button disabled={busy} title="仅复制到剪贴板，不写入共享交接包" onClick={copyLocal}>复制本机目录说明</button>}
    {run&&state&&!state.remote&&<button disabled={busy||state.run!==run} aria-expanded={switching} onClick={()=>chooseDevice(!switching)}>换设备接续</button>}
   </div>
  </div>
  <dialog className="kit-review" aria-label={review?.kind==="plan"?"审阅执行方案":"预览成果"} ref={dialog} onCancel={e=>{if(busy)e.preventDefault();else inspect(undefined)}}>
   {review&&<>
    <div className="kit-review-title">{review.kind==="plan"?"审阅执行方案":"预览成果"}<small>批次 {review.run.slice(0,6)} · 检查点 #{review.seq}</small></div>
    <div className="kit-review-body">
     <strong>验收标准</strong><p>{criteria}</p>
     {review.kind==="plan"?<>
      <label>执行方案<textarea aria-label="执行方案" rows={10} disabled={busy||!!changed} value={review.text} placeholder="尚未收到草稿。可粘贴 Agent 提出的方案，或稍后重新打开。" onChange={e=>inspect({...review,text:e.target.value})}/></label>
      <small>可直接修改。确认后，执行提示词将包含这份方案。</small>
     </>:<>
      <details><summary>对照已确认方案</summary><pre>{state?.plan}</pre></details>
      {lane==="document"&&review.text.length<=160000?<><ReadingView text={review.text}/><details><summary>查看 Markdown 原文</summary><pre>{review.text}</pre></details></>:<pre>{review.text}</pre>}
     </>}
    </div>
    {changed?<p role="alert">交接内容已变化，请关闭后重新审阅。</p>:error&&<p role="alert">{error}</p>}
    <div className="kit-buttons">
     <button disabled={busy} onClick={()=>{inspect(undefined);fail("")}}>返回</button>
     <button className="primary" disabled={busy||!!changed||!review.text.trim()} onClick={()=>decide(review.kind,true)}>{review.kind==="plan"?"确认方案":"确认送审"}</button>
    </div>
   </>}
  </dialog>
  {state?.remote?<div className="sync-pair">
   <strong>{state.connection}</strong>
   {pair?.run===run&&pair?.code&&pair.address&&pair.pin&&<Pairing key={run} code={pair.code} address={pair.address} pin={pair.pin}/>}
   <small>本机交接目录已暂停。请保持接手设备的客户端运行，直至确认送审。</small>
   <button disabled={busy} onClick={()=>perform("recover")}>收回本机</button>
  </div>:
  switching&&state&&<div className="sync-pair">
   <p>先停止旧 Agent。切换后，只有新批次可回交。</p>
   {state.github?<div className="github-transfer">
    <label><input type="checkbox" checked={withCode} onChange={e=>selectSnapshot(e.target.checked?"":undefined)}/> 同时交接 GitHub 代码版本</label>
    {withCode&&<>
     {systemPicker}
     <small>先用 git status 核对修改，暂存需要带走的文件。在原机项目根目录运行，可将客户端名称换成完整路径。推送包含 Git 历史和暂存内容，任务包单独传输。</small>
     <code>{publish}</code>
     <button onClick={()=>copy(publish,"推送命令")}>复制推送命令</button>
     <label>交接提交号<input value={snapshot} placeholder="粘贴推送成功后输出的 40 位提交号" autoComplete="off" spellCheck={false} onChange={e=>selectSnapshot(e.target.value.trim().toLowerCase())}/></label>
     <small>{invalidCommit?"请填入完整提交号。":"接手设备将按此版本恢复，请核对推送结果。"} 工作台不会连接 GitHub 验证该值。</small>
    </>}
   </div>:<small>如需同步代码，请在项目配置中填写 GitHub HTTPS 地址并刷新任务资料。</small>}
   <div className="kit-buttons">
    {state.canSync&&<button disabled={busy||invalidCommit} onClick={()=>perform("pair")}>内网自动同步</button>}
    <button disabled={busy||invalidCommit} onClick={()=>perform("rotate")}>生成新批次并下载 ZIP</button>
   </div>
   {!state.canSync&&<small>内网自动同步尚未启用。配置方法见使用手册第 05 章。</small>}
  </div>}
  {state?.github&&state.commit&&!switching&&<div className="github-transfer">
    <strong>本批次代码 · {state.commit.slice(0,12)}</strong>
    {systemPicker}
    <small>在接手设备的客户端目录运行。核对提交后将新建工作目录，仓库访问需单独授权。</small>
    <code>{restore}</code>
    <button onClick={()=>copy(restore,"恢复命令")}>复制恢复命令</button>
  </div>}
  {preview}
  {note&&<small role="status">{note}</small>}
  {error&&<p role="alert">{error}</p>}
  {manual&&<textarea aria-label="手动复制内容" readOnly value={manual} onFocus={e=>e.target.select()}/>}
  {run&&state&&<>
   {state.warning&&<p role="alert">{state.warning}</p>}
   {!state.remote&&state.warning&&<button disabled={busy} onClick={()=>perform("recover")}>从已保存检查点重建目录</button>}
  </>}
  {!state?.remote&&run&&state&&<details>
   <summary>更多交接操作</summary>
   <div className="kit-tools">
    <div className="kit-line">
     <div><strong>本机交接文件</strong>{state.path?<code>{state.path}</code>:<small>复制交接提示词后显示本机路径。</small>}</div>
     {state.path&&<button onClick={()=>copy(state.path,"路径")}>复制路径</button>}
    </div>
    <div className="kit-line">
     <div><strong>进度与草稿</strong><small>每 4 秒检查一次文件变化。</small></div>
     <button disabled={busy} onClick={()=>perform("save")}>保存检查点</button>
    </div>
    <div className="kit-line">
     <div><strong>离线接续</strong><small>导回时请保留 .handoff 文件夹。</small></div>
     <div className="kit-buttons">
     <button disabled={busy} onClick={()=>perform("zip")}>下载接续 ZIP</button>
     <button disabled={busy} onClick={()=>file.current?.click()}>导入接续 ZIP</button>
     <input type="file" aria-label="接续压缩包" hidden accept=".zip" ref={file} onChange={e=>{const f=e.target.files?.[0];if(f)perform("restore",f);e.target.value=""}}/>
     </div>
    </div>
    <button className="kit-end" disabled={busy} onClick={()=>perform("stop")}>结束文件交接</button>
   </div>
  </details>}
  {!state?.remote&&(!run?children:state?.plan&&!state.prepared&&!state.early&&<ResultImport key={run} preview busy={busy} submit={text=>decide("result",false,text)}/>)}
 </section>
}

type Entry={at:string;seq:number;run:string;version:number;device:string;progress:string;draft:number;changes:number};
export function WorkLog({api,id}:{api:API;id:string}){
 const [items,set]=useState<Entry[]>([]),[error,fail]=useState("");
 useEffect(()=>{
  let stop=false;
  async function read(){
   try{const data=await api<Entry[]>("/api/file-handoff",{id,action:"history"});if(!stop){set(data);fail("")}}
   catch(e){if(!stop)fail((e as Error).message)}
  }
  read();const timer=setInterval(read,10000);
  return ()=>{stop=true;clearInterval(timer)};
 },[id]);
 return <section className="work-log">
  <header><strong>工作记录</strong><small>最近 100 个检查点 · 仅负责人可见</small></header>
  {error?<p role="alert">{error}</p>:!items.length?<p>还没有保存过进度。</p>:items.map((v,i)=><article key={v.run+":"+v.seq+":"+v.at}>
   <div className="log-title"><b>{v.device} · 检查点 #{v.seq}</b><time dateTime={v.at}>{new Date(v.at).toLocaleString()}</time></div>
   {v.progress&&v.progress!==items[i-1]?.progress?<Progress value={v.progress}/>:<p>{v.progress?"进度与上次相同":"已保存文件检查点"}</p>}
   <details><summary>查看原始记录</summary><small>第 {v.version} 版 · {v.changes} 个文件改动 · 草稿 {v.draft} 字节</small><pre>{v.progress}</pre></details>
  </article>)}
 </section>
}

type Lesson={text:string;lane:string;tags:string;revision:number;by:string;at:string};
export function Experience({active,api,id,version,lane,body,progress}:{active:boolean;api:API;id:string;version:number;lane:string;body:string;progress?:string}){
 const [model,set]=useState<Lesson>();
 const [note,tell]=useState("");
 const [busy,working]=useState(false);
 const [published,publish]=useState(false);
 async function send(action:string){
  working(true);tell("");
  try{
   const v=await api<Lesson>("/api/experience",{id,version,action,text:model?.text,tags:model?.tags,lane:model?.lane,revision:model?.revision||0});
   publish(!!v.text);
   if(action==="get"&&!v.revision){
    const decision=progress?.split("## 已尝试与决策")[1]?.split("##")[0]?.trim();
    const lines=body.split("\n").filter(s=>!s.startsWith("#")&&/建议|注意|避免|决策|必须|应当|约定/.test(s));
    v.text=(decision||lines.slice(0,3).join("\n")||(lane==="document"?body:"")).slice(0,600)
   }
   set(v);
   if(action!=="get")tell(action==="save"?"已保存。新任务认领或原任务刷新时按相关性匹配。":"已停用。历史快照保持不变。");
  }catch(e){tell((e as Error).message)}
  finally{working(false)}
 }
 useEffect(()=>{if(active&&!model&&!busy)send("get")},[active]);
 return <details open className="path-kit">
  <summary>项目经验 · 从已验收的第 {version} 版提炼</summary>
  {model&&<>
   <small>{published?"已发布 · "+model.by+" · 修订 "+model.revision:"草稿仅供核对。保留可复用的约定、验证方法或踩坑经验。"} 项目成员可见。</small>
   <label>经验内容<textarea rows={4} maxLength={1000} value={model.text} onChange={e=>set({...model,text:e.target.value})}/></label>
   <label>匹配词<input maxLength={160} placeholder="例如：撤权、下载链接、permission.go" value={model.tags} onChange={e=>set({...model,tags:e.target.value})}/></label>
   <label>适用范围<select value={model.lane} onChange={e=>set({...model,lane:e.target.value})}><option value={lane}>同类型任务</option><option value="">项目内所有任务类型</option></select></label>
   <div className="kit-buttons"><button className="primary" disabled={busy||!model.text.trim()} onClick={()=>send("save")}>确认保存经验</button>
    {published&&<button disabled={busy} onClick={()=>send("withdraw")}>停用经验</button>}</div>
  </>}
  {note&&<small role="status">{note}</small>}
 </details>
}
