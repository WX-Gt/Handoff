import {useState,useMemo} from "react";
import type {Profile} from "./Execution";
import {compareLines} from "./VersionDiff";

export type WorkMode=""|"analyze"|"develop";
export const labels={"":"生成交付物",analyze:"只读分析",develop:"隔离开发"};
type Change={path:string;before:string;after:string;created?:boolean};
export type WorkResult={kind:string;head?:string;baseline:string;checks:string[];files:string[];changes?:Change[];suite:string};

function Authorize({solo,id}:{solo:boolean;id:string}){
 const cmd="node workspace-access.mjs "+(solo?"solo":"team")+" "+id;
 const [message,set]=useState("");
 return <details className="work-grant">
   <summary>本机授权 · 首次执行或授权到期时需要</summary>
   <p>在运行服务的电脑上打开 Handoff 安装目录，执行以下命令。核对账户、真实路径和文件后输入 read 或 develop。授权仅限本任务，24 小时有效。</p>
   <code>{cmd}</code>
   <button type="button" onClick={async()=>{try{await navigator.clipboard.writeText(cmd);set("已复制")}catch{set("请手动复制命令")}}}>{message||"复制命令"}</button>
   <small>命令末尾追加「 revoke」可撤销授权。需要容器测试时请查阅手册第 05 章。</small>
 </details>
}

export function WorkLauncher({initial,solo,id,profile,retry,busy,run,lane}:{
 initial?:WorkMode;solo:boolean;id:string;profile?:Profile;retry:boolean;busy:boolean;run:(mode:WorkMode)=>void;lane:string
}){
 const [mode,choose]=useState<WorkMode>(initial||"");
 const files=profile?.resources.filter(r=>r.kind!=="access")||[];
 const error=!profile?.root?"请在项目配置中补充本机工作目录，再刷新交接依据。":!files.length?"请在交接依据中选择项目文件。":mode==="develop"&&!files.some(f=>f.write)?"请在项目配置中允许修改目标源码，并刷新交接依据。":"";
 return <section className="work-launch" aria-label="执行方式与范围">
  <div className="work-controls">
   <label>执行方式<select aria-label="执行方式" value={mode} onChange={e=>choose(e.target.value as WorkMode)}>
    <option value="">生成交付物</option><option value="analyze">只读分析</option><option value="develop">隔离开发</option>
   </select></label>
   <button type="button" className="primary" disabled={busy||!!(mode&&error)} onClick={()=>run(mode)}>{retry?"重试：再次交给执行 Agent":"交给执行 Agent"}</button>
  </div>
  {!mode?<small>按现有模板生成{lane==="frontend"?" Team.tsx":lane==="backend"?"单个 Go 文件":" Markdown 文档"}。分析或修改项目文件时，请切换执行方式。</small>:<>
    <p>{mode==="analyze"?"仅分析选定文件，交回 Markdown 报告。":"在隔离工作区修改已授权文件。验收后由负责人另行确认合入。"}</p>
    {error?<p role="alert">{error}</p>:<>
     <div className="work-files"><small>{profile?.root}</small>
       {files.map(f=><div key={f.path}><span>{mode==="develop"&&f.write?"可修改":"只读"}</span><code>{f.path}</code></div>)}</div>
     <small>选定文件的当前内容会发送给模型。项目成员可查看候选及变更内容，请先核对敏感信息。</small>
     <Authorize solo={solo} id={id}/>
    </>}
  </>}
 </section>
}

function FileReview({change:c}:{change:Change}){
 const [open,set]=useState(false);
 const diff=useMemo(()=>open?compareLines(c.before,c.after):null,[c,open]);
 return <details onToggle={e=>set(e.currentTarget.open)}>
  <summary>{c.created?"新增":"修改"}　<code>{c.path}</code>{diff&&<span>　+{diff.added}　−{diff.removed}</span>}</summary>
  {open&&(diff&&diff.added+diff.removed>0?<div className="diff-lines" tabIndex={0} aria-label={c.path+" 文件差异"}>
    {diff.rows.map((row,i)=><div key={i} className={row.kind}>
     <span>{row.before}</span><span>{row.after}</span><span>{{add:"+",remove:"−",same:" "}[row.kind]}</span><code>{row.text}</code>
    </div>)}</div>:<><p>文件较长或只涉及换行格式，请核对前后原文。</p>
    <details><summary>修改前</summary><pre>{c.before}</pre></details><details><summary>修改后</summary><pre>{c.after}</pre></details></>)}
 </details>
}

export function WorkReview({work:w,merged,merge,solo,id,root,busy}:{
 work:WorkResult;merged?:string;merge?:()=>void;solo:boolean;id:string;root?:string;busy:boolean
}){
 const changes=w.changes||[];
 return <section className="work-review" aria-label="项目变更与验证">
  <h4>{changes.length?"文件变更 · "+changes.length:"分析范围 · "+w.files.length+" 个文件"}</h4>
  <small>{w.kind} · {w.head?"HEAD "+w.head.slice(0,10)+" · ":""}快照 {w.baseline.slice(0,10)}</small>
  <details><summary>本次读取的文件</summary>{w.files.map(path=><div key={path}><code>{path}</code></div>)}</details>
  {changes.map(c=><FileReview key={c.path} change={c}/>)}
  <ul>{w.checks.map((s,i)=><li key={i}>{s}</li>)}</ul>
  {changes.length>0&&(merged?<p className="merge-confirmed">已合入项目 · {new Date(merged).toLocaleString("zh-CN")}</p>:merge?<>
   <p>已验收，尚未写入。合入将核对所有输入文件和 Git 基线，保留未提交状态。</p>
   <button className="primary" disabled={busy} type="button" onClick={()=>{
    if(window.confirm("将已验收的 "+changes.length+" 个文件写入 "+root+"？\n\n"+changes.map(c=>c.path).join("\n")+"\n\n不会自动提交或部署。"))merge()
   }}>确认合入项目</button>
   <Authorize solo={solo} id={id}/>
  </>:<small>此版本未合入。验收仅归档候选文件和报告。</small>)}
 </section>
}
