// Page binding is a one-way fingerprint. Authentication still uses the HttpOnly cookie.
let tag="";
let generation=0;
let resetting=false;
const storageKey="handoff-session-change";

function resetPage(){
  if(resetting)return;
  resetting=true;
  const root=document.getElementById("root");
  if(root)root.hidden=true;
  window.location.reload();
}
export function bindSession(next:string){
  generation++;
  tag=next;
}

export function announceSession(){
  try{localStorage.setItem(storageKey,crypto.randomUUID())}catch{}
}

export function boundURL(path:string){
  if(!tag)return path;
  return path+(path.includes("?")?"&":"?")+"sessionTag="+encodeURIComponent(tag);
}
export async function sessionFetch(path:string,init?:RequestInit){
  const current=generation;
  const headers=new Headers(init?.headers);
  if(tag)headers.set("X-Handoff-Session",tag);
  const response=await fetch(path,{...init,headers,cache:"no-store"});
  if(current!==generation||resetting)throw Error("登录状态已变化");
  if(tag&&response.status===401) {
    resetPage();
    throw Error("会话已过期或账号已切换");
  }
  return response;
}
export function watchSession(){
  const verify=()=>{if(tag)void sessionFetch("/api/me").catch(()=>{})};
  function changed(event:StorageEvent){if(event.key===storageKey)verify()}
  window.addEventListener("storage",changed);
  window.addEventListener("focus",verify);
  window.addEventListener("pageshow",verify);
  return ()=>{
    window.removeEventListener("storage",changed);
    window.removeEventListener("focus",verify);
    window.removeEventListener("pageshow",verify);
  };
}
