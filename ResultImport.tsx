import {useRef,useState} from "react";

export default function ResultImport({submit, busy, preview=false}: {
  preview?:boolean;
  submit:(text:string)=>void;
  busy:boolean;

}) {
  const [report,setReport]=useState("");
  const [error,setError]=useState("");
  const [filename,setFilename]=useState("");
  const readSeq=useRef(0);
  const input=useRef<HTMLInputElement>(null);
  const review=useRef<HTMLDetailsElement>(null);
  const picker=<input ref={input} type="file" hidden aria-label="结果文件" accept=".md,text/markdown" onChange={async e=>{
    const file=e.target.files?.[0];
    if(!file)return;
    if(review.current)review.current.open=true;
    setError("");
    const seq=++readSeq.current;
    e.target.value="";
    if(file.size>512*1024){setError("请上传 512 KiB 以内的结果文件。");return}
    try{
      const text=new TextDecoder("utf-8",{fatal:true}).decode(await file.arrayBuffer());
      if(readSeq.current===seq){
        if(!text.trim()){setError("文件为空，请检查后重新上传。");return}
        setReport(text);setFilename(file.name);
      }
    }catch{if(readSeq.current===seq)setError("无法读取文件，请使用 UTF-8 编码。")}
  }}/>;
  const form=<details ref={review}>
    <summary>手动回交</summary>
    <div className="kit-import">
     <div className="kit-file">
      {picker}
      <button type="button" onClick={()=>input.current?.click()}>选择结果文件</button>
      <span>{filename||"Markdown · UTF-8 · 最大 512 KiB"}</span>
     </div>
     <textarea rows={5} aria-label="回交内容" placeholder="也可以直接粘贴 RESULT.md 的完整内容…" value={report} onChange={e=>{readSeq.current++;setFilename("");setError("");setReport(e.target.value)}}/>
     {error && <p role="alert">{error}</p>}
     <div className="kit-line">
      <small>首行保留回交标记，第二行起填写正文或源码。</small>
      <button type="button" className="primary" disabled={busy||!!error||!report.trim()} onClick={()=>submit(report)}>{preview?"预览回交内容":"提交为候选版本"}</button>
     </div>
    </div>
  </details>;
  return form;
}
