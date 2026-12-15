import {createContext,useContext,useEffect,useRef,useState,type ReactNode} from "react";

const Network=createContext({useProxy:true,settings:()=>{}});
export const useNetwork=()=>useContext(Network);

export function NetworkSettings({me,children}:{me:string;children:ReactNode}){
 const key="handoff:device-agent-proxy:"+me;
 const read=()=>{try{return localStorage.getItem(key)!=="off"}catch{return true}};
 const [useProxy,setProxy]=useState(read);
 const [problem,setProblem]=useState("");
 const dialog=useRef<HTMLDialogElement>(null);
 useEffect(()=>{
  function sync(e:StorageEvent){if(e.key===key||e.key===null)setProxy(read())}
  window.addEventListener("storage",sync);
  return ()=>window.removeEventListener("storage",sync);
 },[key]);
 function change(){
  try{localStorage.setItem(key,useProxy?"off":"on");setProblem("")}
  catch{setProblem("本次设置仅在当前窗口有效，无法保存到本机。")}
  setProxy(!useProxy);
 }
 return <Network.Provider value={{useProxy,settings:()=>dialog.current?.showModal()}}>
  {children}
  <dialog ref={dialog} className="pr-editor hf-network-settings" aria-labelledby="network-title">
   <h2 id="network-title">设置</h2>
   <small>本机 Agent · 网络</small>
   <div className="net-pref">
    <div><span>使用代理网络</span>
     <small id="network-explain">{useProxy?"优先使用环境变量或 Windows 本机代理，未配置时直连。":"本机规划时直连，不传入代理环境变量。"}</small>
    </div>
    <button type="button" role="switch" aria-label="使用代理网络" aria-checked={useProxy} aria-describedby="network-explain" onClick={change}><span/></button>
   </div>
   <small>仅对 {me} 在本机使用 Codex 和 Claude Code 规划、复盘时生效。不会修改系统设置或团队服务。</small>
   {problem&&<p role="alert">{problem}</p>}
   <div className="plan-buttons"><button type="button" className="primary" onClick={()=>dialog.current?.close()}>完成</button></div>
  </dialog>
 </Network.Provider>
}

export function SettingsButton(){
 const {settings}=useNetwork();
 return <button type="button" className="hf-navbtn hf-settings-btn" aria-label="设置" onClick={settings}>
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" aria-hidden="true">
   <path d="M4 7h3m5 0h8M4 17h8m5 0h3"/><circle cx="9.5" cy="7" r="2.5"/><circle cx="14.5" cy="17" r="2.5"/>
  </svg><span className="hf-navlabel">设置</span>
 </button>
}
