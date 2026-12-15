import {sessionFetch} from "./session";

export type LocalFolder={
  root?:string; revision?:string; invalid?:boolean; ticket?:string; cancelled?:boolean;
  scan?:{name:string;paths:string[];partial:boolean;files:Record<string,string>;visited:number;elapsedMs:number};
};

// Never pass paths or workspace tickets to the shared project API.
export async function workspace(action:"status"|"pick"|"bind"|"disconnect"|"refresh",projectId:string,options:{revision?:string;ticket?:string}={}):Promise<LocalFolder>{
  const res=await sessionFetch("/api/local/workspace",{
    method:"POST",headers:{"Content-Type":"application/json"},
    body:JSON.stringify({action,projectId,revision:options.revision,ticket:options.ticket})
  });
  const data=await res.json().catch(()=>null);
  if(!data||res.status===404||res.status===503)throw Error("请更新并重启本机 Handoff 客户端后再关联目录。");
  if(!res.ok)throw Error(data.error||"本机工作区操作失败，请重新打开项目配置。");
  return data;
}
