import {useRef, useState} from "react";
import {ReadingView} from "./ReadingView";

export default function UserGuide() {
  const dialog=useRef<HTMLDialogElement>(null);
  const article=useRef<HTMLElement>(null);
  const [chapters,setChapters]=useState<string[]>([]);
  const [index,setIndex]=useState(0);
  const [error,setError]=useState(false);
  async function open() {
    dialog.current?.showModal();
    if(chapters.length) return;
    setError(false);
    try {
      const r=await fetch('/guide.md');
      if(!r.ok) throw Error();
      const content=(await r.text()).split(/(?=^## )/m).slice(1);
      if(!content.length) throw Error();
      setChapters(content);
    } catch {setError(true)}
  }
  return <>
    <button type="button" className="guide-open" onClick={open}>使用手册</button>
    <dialog ref={dialog} className="guide-panel" aria-label="使用手册">
      <header><strong>使用手册</strong><a href="/guide.md" download="Handoff-使用手册.md">下载 Markdown</a>
        <button type="button" onClick={()=>dialog.current?.close()}>关闭</button>
      </header>
      {chapters.length ? <>
        <select aria-label="选择章节" value={index} onChange={e=>{setIndex(Number(e.target.value));article.current?.scrollTo(0,0)}}>
          {chapters.map((c,i)=><option key={i} value={i}>{c.split('\n')[0].slice(3)}</option>)}
        </select>
        <article tabIndex={0} ref={article}><ReadingView text={chapters[index]}/></article>
      </> : <p role="status">{error?'手册暂时无法载入，请关闭后重试。':'正在读取手册…'}</p>}
    </dialog>
  </>;
}
