import {useMemo,useState,useEffect} from "react";
import {unified} from "unified";
import remarkParse from "remark-parse";
import remarkGfm from "remark-gfm";
import {toString} from "mdast-util-to-string";
import type {Lane} from "./PromptComposer";
import type {Phase} from "./Projects";
import {ReadingView} from "./ReadingView";

export type RoadmapDraft={phase:Phase;title:string;scope:string;lane:Lane;keys?:string[]};
type Link={id:string;title:string;status:string;roadmap?:string[]};
async function itemKey(item:string){
  const bytes=await crypto.subtle.digest("SHA-256",new TextEncoder().encode(item));
  return Array.from(new Uint8Array(bytes,0,12),n=>n.toString(16).padStart(2,"0")).join("");
}
const markdown=unified().use(remarkParse).use(remarkGfm);

// Prefer explicit list items to introductory paragraphs. Ignore completed GFM
// checkboxes and fenced examples. Prose-only plans split at sentence boundaries.
export function planItems(text:string){
  const blocks=markdown.parse(text).children;
  const hasList=blocks.some(block=>block.type==="list");
  const items=new Set<string>();
  let heading="";
  function add(value:string){
    const line=value.trim().replace(/\s+/g," ");
    if(line)items.add(heading ? heading+" · "+line : line);
  }
  for(const block of blocks){
    if(block.type==="heading")heading=Array.from(toString(block).trim()).slice(0,60).join("");
    if(block.type==="list"){
      for(const item of block.children){
        if(item.checked)continue;
        const parts=item.children.filter(child=>child.type!=="code" && child.type!=="html")
          .map(child=>child.type==="list"
            ? child.children.filter(part=>!part.checked).map(part=>toString(part)).join("；")
            : toString(child));
        add(parts.filter(Boolean).join("；"));
      }
    }else if(!hasList && block.type==="paragraph"){
      toString(block).split(/[。！？；;\n]+/u).forEach(add);
    }
  }
  return [...items];
}

export function suggestLane(text:string):Lane {
  const frontend=/前端|首页|界面|页面|布局|按钮|表单|样式|导航|交互|React|TSX|\b(UI|CSS|Vue|frontend)\b/i.test(text);
  const backend=/后端|数据库|接口|服务端|队列|鉴权|权限|写回|同步|API\b|SQLite|\b(backend|Go|SQL)\b/i.test(text);
  if(frontend===backend || /评估|调研|撰写|编写文档|验收报告/.test(text))return "document";
  return frontend?"frontend":"backend";
}

export function draftCriteria(scope:string,lane:Lane){
  const checks={
    frontend:"- 按实际操作顺序验证每项交互，检查桌面和窄屏下的显示。\n- 检查空数据和操作失败时的提示。",
    backend:"- 为每项功能给出正常输入与异常输入，核对返回结果和数据变化。\n- 说明测试步骤和实际通过情况。",
    document:"- 逐项写明可行性、依据和风险，区分已验证结论与待确认事项。\n- 给出建议的实施顺序与可复核的验收步骤。"
  };
  return "本次交付范围\n"+scope+"\n\n验收要求\n"+checks[lane];
}

function summary(lines:string[]){
  const first=lines[0].split(/[。！？；]/)[0]||lines[0];
  const full=lines.join("、");
  if(Array.from(full).length<=42)return full;
  const chars=Array.from(first);
  const lead=chars.length>34?chars.slice(0,34).join("")+"…":first;
  return lines.length===1?lead:lead+"等 "+lines.length+" 项";
}

export function RoadmapPlan({text,phase,draft,rows,status,open}:{
  rows:Link[];status:Record<string,string>;open:(id:string)=>void;
  text:string;phase:Phase;draft:(value:RoadmapDraft)=>void;
}){
  const items=useMemo(()=>planItems(text),[text]);
  const [keys,setKeys]=useState<string[]>([]);
  useEffect(()=>{
    let live=true;
    Promise.all(items.map(itemKey)).then(values=>{if(live)setKeys(values)});
    return ()=>{live=false};
  },[items]);
  const links=new Map<string,Link[]>();
  for(const row of rows)for(const k of row.roadmap||[]){
    if(!links.has(k))links.set(k,[]);
    links.get(k)!.push(row);
  }
  const [selecting,setSelecting]=useState(false);
  const [checked,setChecked]=useState(()=>new Set(items));
  const selected=items.filter(item=>checked.has(item));
  function compose(){
    if(!selected.length)return;
    const scope=selected.map(item=>"- "+item).join("\n");
    draft({phase,title:summary(selected),lane:suggestLane(scope),scope,keys:keys.filter((_,i)=>checked.has(items[i]))});
  }
  if(!selecting)return <>
    <ReadingView text={text||"尚未填写这一阶段的计划。"}/>
    {keys.map((key,i)=>{
      const list=links.get(key);
      if(!list)return null;
      const done=list.filter(t=>t.status==="delivered").length;
      return <details className="plan-track" key={key}>
        <summary>{items[i]}　·　{list.length===1?status[list[0].status]:"已交付 "+done+" / "+list.length}</summary>
        {list.map(t=><button key={t.id} className="pr-task" onClick={()=>open(t.id)}><span>{t.title}</span><small>{status[t.status]}</small></button>)}
      </details>
    })}
    {items.length>0 && <button className="pr-convert" disabled={!keys.length} onClick={()=>items.length===1?compose():setSelecting(true)}>转为任务</button>}
  </>;
  return <section className="pr-compose" aria-label="从路线起草任务">
    <div className="pr-inline">
      <span>选择要合并到同一任务的计划</span>
      <button onClick={()=>setChecked(new Set(checked.size===items.length?[]:items))}>{checked.size===items.length?"清空选择":"全选"}</button>
    </div>
    <div className="pr-options">
      {items.map(item=><label key={item}>
        <input type="checkbox" checked={checked.has(item)} onChange={e=>{
          const next=new Set(checked);
          if(e.target.checked)next.add(item);else next.delete(item);
          setChecked(next);
        }}/>
        <span>{item}</span>
      </label>)}
    </div>
    <div className="pr-preview">
      <small>已选 {selected.length} / {items.length} 项</small>
      {selected.length>0 && <div>{summary(selected)}</div>}
    </div>
    <div className="pr-actions">
      <button className="primary" disabled={!selected.length} onClick={compose}>生成任务草稿</button>
      <button onClick={()=>setSelecting(false)}>取消</button>
    </div>
  </section>;
}
