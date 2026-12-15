import {sessionFetch} from "./session";
import { useEffect, useRef, useState } from "react";

type GrantAction = "issue" | "revoke";
type GrantResponse = { token?: string; expires?: string; error?: string };
type CopyTarget = "url" | "token" | "instructions";
type Status = { kind: "ok" | "error"; text: string } | null;

type SaveHandle={name:string;createWritable:()=>Promise<FileSystemWritableFileStream>};
type SavePicker=(options:{suggestedName:string})=>Promise<SaveHandle>;
function AgentTool(){
 const name="handoff-agent.mjs";
 const picker=(window as Window & {showSaveFilePicker?:SavePicker}).showSaveFilePicker;
 const [saving,setSaving]=useState(false);
 const [message,setMessage]=useState("");
 const [fallback,setFallback]=useState(!picker);
 const [saved,setSaved]=useState(false);
 async function save(){
  if(!picker||saving)return;
  setSaving(true);setMessage("");
  try{
   const handle=await picker.call(window,{suggestedName:name});
   if(!handle.name.toLowerCase().endsWith(".mjs")){setMessage("请保留 .mjs 文件扩展名。");return}
   const res=await sessionFetch("/"+name,{redirect:"error"});
   if(!res.ok||!res.headers.get("Content-Type")?.startsWith("application/octet-stream"))throw Error();
   const data=await res.blob();
   const output=await handle.createWritable();
   try{await output.write(data);await output.close()}
   catch(e){await output.abort().catch(()=>{});throw e}
   setSaved(true);setMessage("已保存 "+handle.name);
  }catch(e){
   if((e as Error).name==="AbortError")setMessage("已取消保存");
   else{setMessage("无法另存，请使用普通下载。");setFallback(true)}
  }finally{setSaving(false)}
 }
 return <div className="kit-line">
  <div><strong>命令行工具</strong><small>{name} · Node.js 18+ · 每台设备只需一份</small>
   {message&&<small role="status">{message}</small>}
  </div>
  {fallback?<a className="kit-download" href={"/"+name} download={name} onClick={()=>setSaved(true)}>{saved?"重新下载":"下载命令行工具"}</a>:
   <button type="button" disabled={saving} onClick={save}>{saving?"正在保存…":saved?"另存一份":"下载命令行工具"}</button>}
 </div>
}

function formatExpiry(expires: string | null): string {
  if (!expires) return "";
  const d = new Date(expires);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleString("zh-CN", { hour12: false });
}

export default function AgentPass({ id,occupied=false }: { id: string;occupied?:boolean }) {
  const [token, setToken] = useState<string | null>(null);
  const [expires, setExpires] = useState<string | null>(null);
  const [busy, setBusy] = useState<GrantAction | null>(null);
  const [status, setStatus] = useState<Status>(null);
  const [copyStatus, setCopyStatus] = useState<Status>(null);
  const requestSeq = useRef(0);
  const copyTimer = useRef<number | null>(null);

  const clearCopyTimer = () => {
    if (copyTimer.current !== null) {
      window.clearTimeout(copyTimer.current);
      copyTimer.current = null;
    }
  };

  // 切换任务时清空所有凭证状态，并使进行中的请求失效
  useEffect(() => {
    requestSeq.current += 1;
    setToken(null);
    setExpires(null);
    setBusy(null);
    setStatus(null);
    setCopyStatus(null);
    clearCopyTimer();
  }, [id]);

  useEffect(() => () => clearCopyTimer(), []);

  // 到期后自动从内存中清除令牌
  useEffect(() => {
    if (!token || !expires) return;
    const ms = new Date(expires).getTime() - Date.now();
    if (Number.isNaN(ms)) return;
    const clear = () => {
      setToken(null);
      setExpires(null);
      setStatus({ kind: "error", text: "令牌已过期，如需继续请重新签发。" });
    };
    if (ms <= 0) {
      clear();
      return;
    }
    const t = window.setTimeout(clear, Math.min(ms, 2147483647));
    return () => window.clearTimeout(t);
  }, [token, expires]);

  async function grant(action: GrantAction) {
    const seq = ++requestSeq.current;
    setBusy(action);
    setStatus(null);
    setCopyStatus(null);
    clearCopyTimer();

    if (action === "revoke") {
      // 撤销时立即清除本地令牌，无论服务端结果如何
      setToken(null);
      setExpires(null);
    }

    try {
      const res = await sessionFetch("/api/grant", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id, action }),
      });

      let data: GrantResponse = {};
      try {
        data = (await res.json()) as GrantResponse;
      } catch {
        data = {};
      }
      if (seq !== requestSeq.current) return;

      if (!res.ok || data.error) {
        setStatus({
          kind: "error",
          text: data.error ? `操作失败：${data.error}` : `操作失败（HTTP ${res.status}）`,
        });
        return;
      }

      if (action === "issue") {
        if (typeof data.token !== "string" || data.token.length === 0) {
          setStatus({ kind: "error", text: "服务器未返回有效令牌，请稍后重试。" });
          return;
        }
        setToken(data.token);
        setExpires(typeof data.expires === "string" ? data.expires : null);
        setStatus({ kind: "ok", text: "新令牌已签发，之前的令牌已立即失效。" });
      } else {
        setStatus({ kind: "ok", text: "访问已撤销，令牌已从本页清除。" });
      }
    } catch {
      if (seq !== requestSeq.current) return;
      setStatus({ kind: "error", text: "网络错误，请检查连接后重试。" });
    } finally {
      if (seq === requestSeq.current) setBusy(null);
    }
  }

  async function copy(target: CopyTarget) {
    clearCopyTimer();
    const label = {url:"任务地址",token:"令牌",instructions:"API 接入说明"}[target];
    const url=`${window.location.origin}/api/agent/${encodeURIComponent(id)}`;
    const instructions=[
      "请通过 Handoff 单任务 API 执行任务。任务地址为 "+url,
      "只从本机环境变量 HANDOFF_TASK_TOKEN 读取令牌，使用 Authorization: Bearer <token>。不要打印令牌或把它写入文件。",
      "GET 任务地址读取任务、验收条件、记忆、上一版与允许的操作。仅在 ready 且 operations 包含 submit 时执行。",
      "GET /checkpoint 恢复进度。POST /progress 报告进展，POST /checkpoint 可另附 draft 字符串保存草稿。",
      "POST /submit 提交完整正文，可附 summary 和 tests 字符串。代码任务直接提交单个源文件，不加 Markdown 围栏。提交后等待人工验收。",
      "子路径均追加到任务地址。POST 使用 application/json，包含 text、base（当前 baseVersion）、kitRevision、seq（当前序号）和唯一 key（8 至 128 字节）。每次成功写入后更新序号。",
      "重试沿用原请求和 key。遇到 409 重新读取上下文，GET /feedback 查看退回意见。修订须使用新 key。"
    ].join("\n");
    const value=target==="url"?url:target==="token"?token:instructions;

    if (!value) {
      setCopyStatus({ kind: "error", text: "当前没有可复制的令牌。" });
      return;
    }
    if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") {
      setCopyStatus({ kind: "error", text: "当前浏览器不支持剪贴板，或页面不是安全上下文（HTTPS）。" });
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      setCopyStatus({ kind: "ok", text: `${label}已复制。` });
    } catch {
      setCopyStatus({ kind: "error", text: `${label}复制失败，请检查剪贴板权限。` });
    }
    copyTimer.current = window.setTimeout(() => {
      setCopyStatus(null);
      copyTimer.current = null;
    }, 4000);
  }

  const expiryText = formatExpiry(expires);
  const hasToken = token !== null;

  return (
    <details id="task-grant" className="kit-grant">
      <summary>Agent API · 智能体访问凭证
        <span data-active={hasToken}>{hasToken?"本页已签发":"本页未持有令牌"}</span>
      </summary>
      <div className="kit-tools">
        <p>{occupied?"当前任务已通过其他通道交接。请沿原通道回交，API 仅供查询或提交建议。":"使用 API 上报进度、保存草稿并提交结果。交付后由负责人验收。"}</p>
        <div className="kit-line">
          <div><strong>任务令牌</strong>
           <small>{hasToken&&expiryText?"有效期至 "+expiryText:"仅限本任务，有效期 1 小时。刷新后需重新签发。"}</small>
          </div>
          <div className="kit-buttons">
            <button type="button" disabled={!!busy} onClick={()=>grant("issue")}>{busy==="issue"?"签发中…":hasToken?"轮换令牌":"签发令牌"}</button>
            {hasToken&&<button type="button" onClick={()=>copy("token")}>复制令牌</button>}
            <button type="button" className="kit-end" disabled={!!busy} onClick={()=>grant("revoke")}>{busy==="revoke"?"撤销中…":"撤销访问"}</button>
          </div>
        </div>
        <small>令牌只放在本机环境变量 HANDOFF_TASK_TOKEN 中，请勿粘贴到对话。轮换或撤销后旧令牌失效。</small>
        <div className="kit-line">
          <div><strong>接入信息</strong><small>可发给 Agent，不含令牌。</small></div>
          <div className="kit-buttons">
            <button type="button" onClick={()=>copy("url")}>复制任务地址</button>
            <button type="button" onClick={()=>copy("instructions")}>复制 API 接入说明</button>
          </div>
        </div>
        <div aria-live="polite">
          {status&&<small data-kind={status.kind}>{status.text}</small>}
          {copyStatus&&<small data-kind={copyStatus.kind}>{copyStatus.text}</small>}
        </div>
        <AgentTool/>
      </div>
    </details>
  );
}
