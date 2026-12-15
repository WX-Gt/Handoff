type State={status:string;workMode?:string;mergedAt?:string;inHandoff?:boolean;fileRun?:string;syncRun?:boolean};
export function statusKey(t:State){
 if(t.status==="delivered"&&t.workMode==="develop"&&!t.mergedAt)return "merge";
 if(t.status==="ready"&&(t.fileRun||t.inHandoff||t.syncRun))return "running";
 return t.status;
}
export function StatusPill({task,label}:{task:State;label:string}){
 const key=statusKey(task);
 return <span className={"ws-status s-"+key}>{key==="merge"?"待合入":task.mergedAt&&task.status==="delivered"?"已合入":label}</span>
}
export function ReceiptIcon(){
 return <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.65" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
  <circle cx="12" cy="12" r="9.4"/><path d="m7.6 12 3.1 3.1 5.8-6.1"/>
 </svg>
}
export function TaskIcon({lane}:{lane?:string}){
 return <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.55" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
 {lane==="frontend"?<path d="M4 4h16a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1Zm0 5h16M9 9v11"/>:
 lane==="backend"?<path d="m2 7 10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5"/>:
 <path d="M6 2h8l5 5v14a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1Zm8 0v6h5M9 12h6m-6 4h4"/>}
 </svg>
}
