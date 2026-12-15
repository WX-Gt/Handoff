import specs from "./prompt-specs.json";
import scenes from "./prompt-scenes.json";

export type Lane = keyof typeof specs;
export type Plan = {scene:string;instructions:string;constraints:string;template?:string};

export function initialPlan(lane:Lane):Plan {
  const preset=scenes[lane][0];
  return {scene:preset.name,instructions:preset.instructions,constraints:""};
}

export default function PromptComposer({lane,plan,onChange}:{
  lane:Lane;plan:Plan;onChange:(plan:Plan)=>void
}) {
  return <fieldset className="prompt-composer"><legend>执行约定</legend>
    <label>任务场景<select value={plan.scene} onChange={e=>{
      const preset=scenes[lane].find(item=>item.name===e.target.value);
      onChange({...plan,scene:e.target.value,instructions:preset?.instructions||""});
    }}>{scenes[lane].map(item=><option key={item.name}>{item.name}</option>)}<option>自定义</option></select></label>
    <label>执行要求<textarea required maxLength={2000} rows={3} value={plan.instructions} onChange={e=>onChange({...plan,instructions:e.target.value})}/></label>
    <label>补充约束（选填）<textarea maxLength={2000} rows={2} value={plan.constraints} onChange={e=>onChange({...plan,constraints:e.target.value})}/></label>
    <small>{specs[lane].offline}</small>
  </fieldset>;
}
