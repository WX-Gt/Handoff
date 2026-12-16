import {useState} from "react";

export type DeliveryEvent = {
  kind:string;
  at:string;
  actor:string;
  source:string;
  version?:number;
  kitRevision?:number;
};

const actions:Record<string,string> = {
  handoff:"生成交接目录",closed:"结束文件交接",
  "plan-confirmed":"认领人确认方案",submitted:"认领人确认送审",
  merged:"合入项目文件",
  published:"发布任务", claimed:"认领任务", refreshed:"刷新交接依据", queued:"进入执行队列",
  generated:"生成候选", imported:"导入候选", rejected:"退回修订", approved:"批准交付",
  read:"标为已读", manual:"恢复文件交接", failed:"执行失败", interrupted:"执行中断"
};

const sources:Record<string,string> = {
  folder:"文件交接",
  dispatch:"调度中心",runner:"成员设备",
  workspace:"工作台", solo:"个人模式自动认领", move:"项目迁移", markdown:"Markdown 交接",
  "agent-api":"任务授权接口", codex:"Codex CLI", claude:"Claude Code CLI",
  revision:"退回后自动入队", recovery:"服务重启", legacy:"旧版接口"
};

function versionLabel(event:DeliveryEvent) {
  if(event.kind==="refreshed")return "资料版本 "+(event.kitRevision??0);
  if(!event.version)return "";
  const target=["queued","failed","interrupted"].includes(event.kind);
  return (target?"目标第 ":"第 ")+event.version+" 版";
}

export default function DeliveryTimeline({events=[]}:{events?:DeliveryEvent[]}) {
  const [expanded,setExpanded]=useState(true);
  const partial=events[0]?.kind!=="published";
  return <details open className="delivery-timeline" onToggle={e=>setExpanded(e.currentTarget.open)}>
    <summary>交付时间线 · {events.length} 条{partial && " · 历史记录不完整"}</summary>
    {partial && <p>此任务的早期操作未记录，无法确认当时的时间、操作者或来源。</p>}
    {expanded && events.length>0 && <ol aria-label="交付操作，最新在前">
      {events.slice().reverse().map((event,i)=>
        <li key={events.length-i} data-success={event.kind==="approved"||event.kind==="merged"}>
          <div><span>{actions[event.kind]??"未知操作"}</span>
            <span>{versionLabel(event)}</span>
            <time dateTime={event.at}>{new Date(event.at).toLocaleString("zh-CN",{hour12:false})}</time>
          </div>
          <div>{event.actor} · {sources[event.source]??"来源未记录"}</div>
        </li>)}
    </ol>}
  </details>;
}
