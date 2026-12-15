import agents from "./agent-specs.json";
import specs from "./prompt-specs.json";
import type {Lane} from "./PromptComposer";


export type Agent = keyof typeof agents;
export type AgentChoice = Agent | "auto";

export function selectedAgent(lane:Lane, choice?:AgentChoice): Agent {
  return choice && choice!=="auto" ? choice : specs[lane].defaultAgent as Agent;
}

export function TaskSettings({lane,onLane,children,summary,manual,reset}:{
  children:React.ReactNode;summary:React.ReactNode;manual:boolean;reset:()=>void;
  lane:Lane;onLane:(value:Lane)=>void
}){
  return <section className="agent-selection" aria-label="任务设置">
    {summary}
    <details className="simple-options"><summary>高级设置</summary>
      <label>任务类型<select aria-label="任务类型" value={lane} onChange={e=>onLane(e.target.value as Lane)}>
        {(["frontend","backend","document"] as Lane[]).map(id=><option key={id} value={id}>{specs[id].label}</option>)}
      </select></label>
      {manual&&<button type="button" onClick={reset}>恢复自动判断</button>}
    {children}
    </details>
  </section>;
}
