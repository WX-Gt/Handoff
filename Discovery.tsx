import {useEffect,useRef,useState} from "react";
import {desktop} from "./desktop";
import {workspace,type LocalFolder} from "./workspace";

import type {Profile,Resource} from "./Execution";

const keys=["repo","branch","base","stack","setup","build","start","test","services"] as const;
const fieldLabels={repo:"仓库",branch:"分支",base:"基线版本",stack:"技术栈",setup:"初始化",build:"构建",start:"启动",test:"测试",services:"服务地址",rules:"执行规则"};
const clean=(s:string)=>!/(?:password|token|secret|api[_-]?key|密码|令牌)\s*[:=]|:\/\/[^\s/]+@|-----BEGIN .*PRIVATE KEY|(?:sk-|ghp_|github_pat_)[\w-]{16,}/i.test(s);
const allowed=(path:string)=>path.length<=200&&!/(^|\/)(\.|data(?:-[^/]*)?\/|node_modules\/|dist\/|build\/|vendor\/|target\/|coverage\/|bin\/|obj\/|credentials?\.|secrets?\.|passwords?\.|账号密码|账户密码)|[\\:*?"<>|\x00-\x1f]/i.test(path)&&clean(path);
const resource=(path:string):Resource=>{
  const frontend=/\.(tsx|jsx|vue|css|scss|html|svelte)$/i.test(path);
  const reference=/\.(md|txt)$/i.test(path);
  return {path,kind:reference?"reference":"source",lane:frontend?"frontend":/\.(go|rs|cs|java)$/i.test(path)?"backend":"",note:"",agent:""};
};
function repoAddress(raw:string){
  const value=raw.trim().replace(/^git@([^:]+):/,"ssh://$1/").replace(/^ssh:\/\/git@/,"ssh://");
  try{const u=new URL(value);if(!["https:","http:","ssh:"].includes(u.protocol)||u.password||u.username||u.search||u.hash||!clean(value))return "";return value}catch{return ""}
}
export function emptyProfile():Profile{
  return {root:"",version:0,repo:"",branch:"",base:"",stack:"",setup:"",build:"",start:"",test:"",services:"",login:"",rules:"",resources:[]};
}

type Folder={name:string;paths:string[];read:(path:string)=>Promise<string>;partial:boolean};
async function folderIndex(entries:FileList):Promise<Folder>{
  const files=new Map<string,File>();
  const name=entries[0]?.webkitRelativePath.split("/")[0]||"";
  for(const file of Array.from(entries)){
    const path=file.webkitRelativePath.slice(name.length+1);
    if(path&&path.length<300)files.set(path,file);
  }
  return {name,paths:[...files.keys()],partial:false,read:async path=>{
    const f=files.get(path);
    return f&&f.size<=512*1024?await f.text():"";
  }};
}

// Directory handles are used only by this browser. Do not follow file paths supplied by a server.
async function readFolder(root:any):Promise<Folder>{
  const paths:string[]=[];
  let count=0;
  async function visit(dir:any,prefix:string,depth:number){
    for await(const [name,entry] of dir.entries()){
      if(++count>12000)break;
      const path=prefix+name;
      if(entry.kind==="directory"){
        if(depth<8&&allowed(path+"/"))await visit(entry,path+"/",depth+1);
      }else if(allowed(path))paths.push(path);
    }
  }
  await visit(root,"",0);
  return {name:root.name,paths,partial:count>12000,read:async path=>{
    try{
      const parts=path.split("/");
      if(parts.some(p=>!p||p==="."||p===".."))return "";
      let dir=root;
      for(const part of parts.slice(0,-1))dir=await dir.getDirectoryHandle(part);
      const f=await (await dir.getFileHandle(parts.at(-1))).getFile();
      return f.size<=512*1024?await f.text():"";
    }catch{return ""}
  }};
}

type Finding={name:string;profile:Profile;architecture:string;warnings:string[];portable:boolean};
export async function inspectFolder(folder:Folder):Promise<Finding>{
  const {name,paths,read}=folder;
  const p=emptyProfile(), warnings:string[]=[],stack:string[]=[];
  if(folder.partial)warnings.push("部分内容因扫描上限或访问限制已跳过，请核对结果。");
  const pkgText=await read("package.json"),go=await read("go.mod"),cargo=await read("Cargo.toml");
  if(pkgText){
    stack.push("Node.js");
    try{
      const pkg=JSON.parse(pkgText);
      const deps={...pkg.dependencies,...pkg.devDependencies};
      for(const [dep,label] of Object.entries({react:"React",vue:"Vue",next:"Next.js",typescript:"TypeScript",esbuild:"esbuild",vite:"Vite",express:"Express"}))if(deps[dep])stack.push(label);
      const manager=paths.includes("pnpm-lock.yaml")?"pnpm":paths.includes("yarn.lock")?"yarn":"npm";
      p.setup=manager==="npm"&&paths.includes("package-lock.json")?"npm ci":manager+" install";
      const command=(...choices:string[])=>{
        const k=choices.find(k=>typeof pkg.scripts?.[k]==="string");
        return k?manager+" run "+k:"";
      };
      p.build=command("build:team","build","compile");
      p.start=command("dev","start","serve","team");
      p.test=command("test:handoff","test","check");
      const script=pkg.scripts?.[p.start.split(" ").at(-1)!];
      const port=typeof script==="string"&&script.match(/(?:--port[= ]|PORT=|-p )(\d{2,5})\b/)?.[1];
      if(port&&Number(port)<=65535)p.services="http://127.0.0.1:"+port;
    }catch{warnings.push("package.json 格式有误，请核对命令。")}
  }
  if(paths.some(x=>/\.tsx?$/.test(x))&&!stack.includes("TypeScript"))stack.push("TypeScript");
  if(go){
    stack.push("Go "+(go.match(/^go\s+([\d.]+)/m)?.[1]||""));
    p.setup ||= "go mod download";p.build ||= "go build ./...";
    if(paths.includes("main.go"))p.start ||= "go run .";
    p.test=[p.test,"go test ./..."].filter(Boolean).join("\n");
  }
  if(cargo){stack.push("Rust");p.build||="cargo build";p.start||="cargo run";p.test||="cargo test"}
  if(paths.some(x=>/\.(csproj|sln)$/i.test(x))){stack.push(".NET");p.setup||="dotnet restore";p.build||="dotnet build";p.start||="dotnet run";p.test||="dotnet test"}
  p.stack=stack.join(" · ");
  const git=await read(".git/config"),head=(await read(".git/HEAD")).trim();
  const origin=git.match(/^\[remote "origin"\][^\[]*/m)?.[0].match(/^\s*url\s*=\s*([^\r\n]+)/m)?.[1];
  if(origin){p.repo=repoAddress(origin);if(!p.repo)warnings.push("已忽略带凭证或不受支持的仓库地址。")}
  let hash=head;
  if(/^ref: refs\/heads\/[\w./-]+$/.test(head)&&!head.includes("..")){
    const ref=head.slice(5);
    p.branch=ref.slice(11);
    hash=(await read(".git/"+ref)).trim();
    if(!hash)hash=(await read(".git/packed-refs")).split(/\r?\n/).find(line=>line.endsWith(" "+ref))?.split(" ")[0]||"";
  }
  if(/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/i.test(hash))p.base=hash;
  const config=await read(".handoff/project.yaml");
  let portable=false;
  if(config){
    try{
      const doc=JSON.parse(config);
      if(doc.format!==1||!Array.isArray(doc.resources))throw Error();
      for(const k of keys){
        const v=doc[k];
        const preferSaved=["setup","build","start","test","services"].includes(k);
        if(typeof v==="string"&&v&&v.length<=4000&&clean(v)&&(preferSaved||!p[k]))p[k]=k==="repo"?repoAddress(v):v;
      }
      for(const r of doc.resources.slice(0,64)){
        if(!r||typeof r.path!=="string"||!allowed(r.path)||!["source","reference"].includes(r.kind)||!["","frontend","backend","document"].includes(r.lane)||!["","external","codex","claude"].includes(r.agent))continue;
        const note=typeof r.note==="string"&&clean(r.note)?r.note.slice(0,180):"";
        p.resources.push({kind:r.kind,path:r.path,note,lane:r.lane,agent:r.agent});
      }
      portable=true;
    }catch{warnings.push("未能解析 .handoff/project.yaml，已改用清单识别。")}
  }
  const rules=await read(".handoff/rules.md");
  if(clean(rules))p.rules=rules.trim().slice(0,4000);
  const rank=(v:string)=>/^(README\.md|main\.go|src\/(main|App|index)\.|Team.tsx|server\.|index\.)/i.test(v)?0:/test|spec|mock|fixture|\.min\./i.test(v)?3:v.split("/").length;
  const list=paths.filter(x=>allowed(x)&&/\.(go|ts|tsx|js|jsx|vue|svelte|rs|cs|java|css|html|md)$/i.test(x)&&!x.endsWith(".min.js")).sort((a,b)=>rank(a)-rank(b)||a.localeCompare(b));
  const seen=new Set(p.resources.map(r=>r.path.toLowerCase()));
  for(const path of list){
    if(p.resources.length>=32)break;
    if(!seen.has(path.toLowerCase())){p.resources.push(resource(path));seen.add(path.toLowerCase())}
  }
  let architecture=(await read(".handoff/architecture.md")).trim();
  if(!architecture||!clean(architecture)){
    const groups=[["frontend","前端"],["backend","后端"],["","公共模块与文档"]];
    architecture=[p.stack&&"技术栈 · "+p.stack,...groups.map(([lane,label])=>{
      const files=p.resources.filter(r=>r.lane===lane).slice(0,4);
      return files.length?"- "+label+" · "+files.map(r=>"`"+r.path+"`").join("、"):"";
    })].filter(Boolean).join("\n");
  }
  if(!p.stack&&!p.resources.length)warnings.push("未识别到常用技术栈，请核对选择的目录或手动填写。");
  return {name,profile:p,architecture:architecture.slice(0,8000),warnings,portable};
}

export function mergeProfile(old:Profile,next:Profile){
  const result={...old,resources:[...old.resources]};
  for(const k of [...keys,"rules"] as const)if(!result[k])result[k]=next[k];
  for(const row of next.resources){
    if(result.resources.length>=64)break;
    if(!result.resources.some(x=>x.path.toLowerCase()===row.path.toLowerCase()))result.resources.push(row);
  }
  return result;
}

export function portableFiles(p:Profile,architecture:string){
  const info:Record<string,unknown>={format:1};
  for(const k of keys)if(p[k]&&clean(p[k]))info[k]=p[k];
  info.resources=p.resources.filter(r=>r.kind!=="access").map(({kind,path,lane,agent,note})=>({kind,path,lane,agent,note}));
  const files={"project.yaml":JSON.stringify(info,null,2)+"\n","architecture.md":architecture+"\n","rules.md":p.rules+"\n"};
  if(Object.values(files).some(v=>!clean(v)||p.root&&v.toLowerCase().replaceAll("\\\\","\\").replaceAll("/","\\").includes(p.root.toLowerCase().replaceAll("/","\\"))))throw Error("内容包含本机路径或疑似凭证，请先清理后同步。");
  return files;
}

export function SyncDirectory({profile,architecture}:{profile:Profile;architecture:string}){
  const [status,show]=useState(""),[busy,wait]=useState(false);
  async function sync(){
    wait(true);show("");
    try{
      const files=portableFiles(profile,architecture);
      const root=await (window as any).showDirectoryPicker({mode:"readwrite"});
      if(!window.confirm("将当前已保存的配置、架构和规则写入 "+root.name+"/.handoff/。同名的 project.yaml、architecture.md 和 rules.md 会被替换。确认继续？"))return;
      const dir=await root.getDirectoryHandle(".handoff",{create:true});
      for(const [name,text] of Object.entries(files)){
        const handle=await dir.getFileHandle(name,{create:true});
        const stream=await handle.createWritable();
        try{await stream.write(text);await stream.close()}catch(e){await stream.abort().catch(()=>{});throw e}
      }
      show("已同步至 "+root.name+"/.handoff/");
    }catch(e){if((e as Error).name!=="AbortError")show("同步未完成，请检查目录权限与这三个文件。"+(e as Error).message)}
    finally{wait(false)}
  }
  return <details><summary>迁移与同步</summary>
    <p>将已保存的配置、架构和执行规则写入所选目录。排除本机目录、登录说明、凭证引用、写权限和附件。换设备后可再次识别。</p>
    {"showDirectoryPicker" in window?<button disabled={busy} type="button" onClick={sync}>同步到目录</button>:<p>请用支持目录写入的 Edge 或 Chrome 打开本机工作台。</p>}
    <small role="status">{status}</small>
  </details>
}

type DiscoveryProps={id?:string;architecture:string;apply?:(f:Finding,withArch:boolean)=>void;onTicket?:(ticket:string)=>void;onBusy?:(busy:boolean)=>void;disabled?:boolean};
export function Discovery({id="",apply,architecture,onTicket,onBusy,disabled}:DiscoveryProps){
  const [linked,link]=useState<LocalFolder>({});
  const [pending,preview]=useState<LocalFolder>();
  const [metrics,measure]=useState("");
  const [loading,load]=useState(desktop&&!!id);
  const [notice,tell]=useState("");
  const [corrupt,repair]=useState(false);
  const active=useRef(true);
  useEffect(()=>{
    active.current=true;
    if(desktop&&id)workspace("status",id).then(link).catch(e=>{
      fail(e.message);repair(e.message.includes("损坏"));
    }).finally(()=>load(false));
    return ()=>{active.current=false};
  },[id]);
  const [result,setResult]=useState<Finding>();
  const [busy,setBusy]=useState(false),[err,fail]=useState("");
  const [include,choose]=useState(false);
  const [applied,mark]=useState(false);
  const input=useRef<HTMLInputElement>(null);
  function clearPreview(){
    preview(undefined);onTicket?.("");setResult(undefined);choose(false);measure("");mark(false);
  }
  async function local(action:"pick"|"refresh"|"bind"|"disconnect"){
    if(action==="disconnect"&&!window.confirm("仅解除当前账号在本机的目录关联，保留项目文件和 Git 设置。确认解除？"))return;
    setBusy(true);onBusy?.(true);fail("");tell("");
    try{
      const data=await workspace(action,id,{revision:linked.revision,ticket:action==="bind"?pending?.ticket:undefined});
      if(data.cancelled||!active.current)return;
      if(action==="disconnect"){
        clearPreview();link({});repair(false);tell("已解除关联，项目文件保持不变。");return;
      }
      if(action==="bind"){
        link(data);preview(undefined);tell("已关联，仅对当前账号和设备生效。");return;
      }
      const meta=data.scan;
      if(!meta)throw Error("未收到扫描结果，请更新本机客户端。");
      const finding=await inspectFolder({...meta,read:async path=>meta.files[path]||""});
      if(!active.current)return;
      if(action==="pick"){preview({root:data.root,ticket:data.ticket});onTicket?.(data.ticket||"")}
      else link({root:data.root,revision:data.revision});
      measure("检查 "+meta.visited+" 项 · "+meta.elapsedMs+" ms");
      setResult(finding);mark(false);choose(!architecture&&!!finding.architecture);
    }catch(e){fail((e as Error).message)}
    finally{if(active.current){setBusy(false);onBusy?.(false)}}
  }
  const locked=busy||loading||disabled;
  async function scan(files?:FileList){
    if(!files&&!("showDirectoryPicker" in window)){input.current?.click();return}
    setBusy(true);fail("");mark(false);
    try{
      const index=files?await folderIndex(files):await readFolder(await (window as any).showDirectoryPicker());
      const value=await inspectFolder(index);
      setResult(value);choose(!architecture&&!!value.architecture);
    }catch(e){if((e as Error).name!=="AbortError")fail("目录读取失败。请重新选择有权访问的项目目录。")}
    finally{setBusy(false)}
  }
  return <section className="discover">
    {desktop?<div className="local-folder">
      <div className="pr-inline"><span>本机工作区</span>
        <button type="button" disabled={locked||corrupt} onClick={()=>local("pick")}>
          {loading?"读取中…":busy?"处理中…":pending||linked.root?"更换目录":"选择目录并识别"}
        </button>
      </div>
      {linked.root&&<div className="local-path">{linked.root}</div>}
      {linked.invalid&&<p role="alert">原目录已移动、替换或无法访问，请重新选择。</p>}
      {pending&&<div className="local-path">{id?"待关联 · ":"创建后关联 · "}{pending.root}</div>}
      <small>仅在本机只读识别，目录关联按账号保存。{apply?"填入并保存的配置和相对路径将与项目成员共享。":""}</small>
      <div className="local-actions">
        {pending?<>{id&&<button type="button" disabled={locked} onClick={()=>local("bind")}>确认关联</button>}
          <button type="button" disabled={locked} onClick={()=>{clearPreview();fail("")}}>{id?"取消更换":"取消关联"}</button></>
          :<>{linked.root&&!linked.invalid&&<button type="button" disabled={locked} onClick={()=>local("refresh")}>重新识别</button>}
          {(linked.root||corrupt)&&<button type="button" disabled={locked} onClick={()=>local("disconnect")}>{corrupt?"清除记录":"解除关联"}</button>}</>}
      </div>
      {notice&&<small role="status">{notice}</small>}
      {metrics&&<small>{metrics}</small>}
    </div>:<>
    <div className="pr-inline"><span>项目目录</span>
      <button type="button" disabled={busy} onClick={()=>scan()}>{busy?"正在分析…":"选择目录并识别"}</button>
      <input type="file" hidden {...{webkitdirectory:""}} ref={input} aria-label="识别文件夹" onChange={e=>{if(e.target.files?.length)scan(e.target.files);e.target.value=""}}/>
    </div>
    <small>浏览器本地读取清单、文件名、Git 和 .handoff 配置。不会自动上传源码。</small></>}
    {applied&&<small role="status">已填入草稿，保留原有配置。保存后生效。</small>}
    {err&&<p role="alert">{err}</p>}
    {result&&<div className="scan-review">
      <p>{result.name} · {result.profile.stack||"未识别技术栈"} · {result.profile.resources.length} 个文件{result.portable?" · 已读取 .handoff":""}</p>
      {result.warnings.map(w=><small key={w}>{w}</small>)}
      <details><summary>核对环境与文件</summary>
        {([...keys,"rules"] as const).map(k=>result.profile[k]&&<pre key={k}>{fieldLabels[k]}　{result.profile[k]}</pre>)}
        <pre>{result.profile.resources.map(r=>r.path).join("\n")}</pre>
      </details>
      <small>需要深入分析时，可在保存项目后发布架构评估任务。</small>
      {apply&&(!id||!pending)&&result.architecture&&<><pre>{result.architecture}</pre>
        <label><input type="checkbox" checked={include} onChange={e=>choose(e.target.checked)}/> {architecture?"用建议替换现有架构":"采用架构建议"}</label></>}
      {apply&&(!id||!pending)&&<div className="pr-inline"><button type="button" disabled={locked} onClick={()=>setResult(undefined)}>{desktop?"仅保留关联":"忽略"}</button>
        <button type="button" disabled={locked} onClick={()=>{apply(result,include);setResult(undefined);mark(true)}}>填入建议</button></div>}
    </div>}
  </section>
}
