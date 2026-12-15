import {useMemo, useState, type ReactNode} from "react";

export function Diff({before,after}:{before:string;after:string}){
  const diff=useMemo(()=>compareLines(before,after),[before,after]);
  if(!diff)return <><h4>变更前</h4><pre>{before}</pre><h4>变更后</h4><pre>{after}</pre></>;
  return <div className="pc-diff" aria-label="文本差异">
    {diff.rows.map((r,i)=><div key={i} className={r.kind}>{r.kind==="add"?"＋ ":r.kind==="remove"?"− ":"　 "}{r.text}</div>)}
  </div>
}

type Row = {kind:"add"|"remove"|"same"; before?:number; after?:number; text:string};

// Bound splitting, the LCS table and the number of DOM rows independently.
export function compareLines(before:string, after:string) {
  if (before.length + after.length > 160_000) return null;
  const lines = (s:string) => s ? s.replace(/\r\n?/g,"\n").split("\n",3001) : [];
  const a=lines(before), b=lines(after);
  const width=b.length+1, cells=(a.length+1)*width;
  if (a.length+b.length>3000 || cells>1_000_000) return null;

  // Intern lines so a long, repeated source line costs one integer comparison.
  const ids = new Map<string,number>();
  function intern(s:string) {
    if (!ids.has(s)) ids.set(s,ids.size);
    return ids.get(s)!;
  }
  const left=a.map(intern), right=b.map(intern);
  const scores=new Uint16Array(cells);
  for(let i=a.length-1;i>=0;i--) {
    for(let j=b.length-1;j>=0;j--) {
      const k=i*width+j;
      scores[k]=left[i]===right[j] ? scores[k+width+1]+1 : Math.max(scores[k+width],scores[k+1]);
    }
  }
  const rows:Row[]=[];
  let i=0, j=0, added=0, removed=0;
  while(i<a.length || j<b.length) {
    const k=i*width+j;
    if(i<a.length && j<b.length && left[i]===right[j]) {
      rows.push({kind:"same",before:i+1,after:j+1,text:a[i]});
      i++; j++;
    } else if(j===b.length || (i<a.length && scores[k+width]>=scores[k+1])) {
      rows.push({kind:"remove",before:i+1,text:a[i]});
      i++; removed++;
    } else {
      rows.push({kind:"add",after:j+1,text:b[j]});
      j++; added++;
    }
  }
  return {rows,added,removed};
}

export default function VersionDiff({versions,target,children}:{
  versions:{body:string}[]; target:number; children:ReactNode;
}) {
  const [open,setOpen]=useState(false);
  const [base,setBase]=useState<number>();
  const [source,setSource]=useState<{target:number; index:number}>();
  const raw=source?.target===target ? source.index : undefined;
  const from=base!==undefined && base!==target ? base : target>0 ? target-1 : 1;
  const before=versions[from]?.body, after=versions[target].body;
  const diff=useMemo(()=>open ? compareLines(before,after) : null,[open,before,after]);
  if(versions.length===1) return <>{children}<p>仅有一版，收到修订稿后可对比。</p></>;
  return <>
    <div className="diff-controls">
      <button type="button" aria-expanded={open} onClick={()=>{setOpen(!open);setSource(undefined)}}>
        {open?"返回正文":"对比版本"}
      </button>
      {open && <label>对比基准
        <select value={from} onChange={e=>{setBase(Number(e.target.value));setSource(undefined)}}>
          {versions.map((_,i)=><option key={i} disabled={i===target} value={i}>第 {i+1} 版</option>)}
        </select>
      </label>}
    </div>
    {!open ? children : <section className="version-diff" aria-label="版本差异">
      <div aria-live="polite">
        <span>第 {from+1} 版 → 第 {target+1} 版</span>
        {target!==versions.length-1 && <span> · 历史版本，仅供查阅</span>}
        {!diff ? <p>文本过长，已跳过逐行对比。请分别查看两版原文。</p> :
          diff.added+diff.removed===0 ? <p>两版正文一致（忽略换行符格式）。</p> :
          <p>新增 {diff.added} 行 · 删除 {diff.removed} 行</p>}
      </div>
      <div className="diff-controls">
        {[from,target].map(i=><button key={i} type="button" aria-pressed={raw===i}
          onClick={()=>setSource(raw===i?undefined:{target,index:i})}>第 {i+1} 版原文</button>)}
        {raw!==undefined && diff && <button type="button" onClick={()=>setSource(undefined)}>显示差异</button>}
      </div>
      {raw!==undefined ? <><p>正在查看第 {raw+1} 版原文</p><pre tabIndex={0} aria-label="候选原文">{versions[raw].body}</pre></> :
        diff && diff.added+diff.removed>0 && <div className="diff-lines" tabIndex={0} aria-label="逐行对比">
          {diff.rows.map((row,i)=><div key={i} className={row.kind}>
            <span>{row.before}</span><span>{row.after}</span>
            <span aria-label={{add:"新增",remove:"删除",same:"未变"}[row.kind]}>
              {{add:"+",remove:"−",same:" "}[row.kind]}
            </span>
            <code>{row.text}</code>
          </div>)}
        </div>}
    </section>}
  </>;
}
