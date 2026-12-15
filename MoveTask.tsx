import {useState} from "react";
import {phases,type Project,type Phase} from "./Projects";

export function MoveTask({projects,current,busy,move}:{
  projects:Project[];current:Project;busy:boolean;move:(project:Project,phase:Phase)=>void
}){
  const [target,setTarget]=useState("");
  const [phase,setPhase]=useState<Phase>("now");
  const choices=projects.filter(p=>p.id!==current.id);
  const destination=choices.find(p=>p.id===target);
  if(!choices.length)return null;
  return <details className="task-move">
    <summary>移动到其他项目</summary>
    <label>目标项目<select value={target} onChange={e=>setTarget(e.target.value)}>
      <option value="">请选择项目</option>
      {choices.map(p=><option value={p.id} key={p.id}>{p.name} · {p.private?"私有":"共享"}</option>)}
    </select></label>
    <label>目标阶段<select value={phase} onChange={e=>setPhase(e.target.value as Phase)}>
      {Object.entries(phases).map(([id,text])=><option key={id} value={id}>{text}</option>)}
    </select></label>
    {destination&&<p>移动后，{destination.private?"目标项目成员":"工作区所有成员"}将能查看任务、提示词和验收标准。请先核对内容。已认领任务会重新获取交接依据，旧交接包随即失效。</p>}
    <button type="button" disabled={busy||!destination} onClick={()=>destination&&move(destination,phase)}>确认移动</button>
  </details>
}
