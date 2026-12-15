// Node 18+. The task token stays in the environment, never in the URL or arguments.
import { readFile } from 'node:fs/promises';
import { parseArgs, TextDecoder } from 'node:util';

const integer = value => {
  if (!/^\d+$/.test(value) || !Number.isSafeInteger(Number(value))) throw Error('版本号和序号须为非负整数');
  return Number(value);
};
async function read(path) {
  const bytes = await readFile(path);
  if (bytes.length > 512 * 1024) throw Error('单个输入文件不能超过 512 KiB');
  return new TextDecoder('utf-8', { fatal:true }).decode(bytes);
}
async function run() {
  const {positionals, values} = parseArgs({
    allowPositionals:true,
    options:Object.fromEntries(['seq','kit','draft','tests','summary'].map(k=>[k,{type:'string'}]))
  });
  const [cmd='context',file,key,base] = positionals;
  const url = new URL(process.env.HANDOFF_TASK_URL || '');
  if (!['localhost','127.0.0.1','[::1]'].includes(url.hostname) || url.protocol!=='http:' ||
      !/^\/api\/agent\/[a-f0-9]{32}$/.test(url.pathname) || url.username || url.password || url.search || url.hash)
    throw Error('需要本机任务 URL');
  const token = process.env.HANDOFF_TASK_TOKEN;
  if (!token || !/^[a-f0-9]{64}$/.test(token)) throw Error('需要 HANDOFF_TASK_TOKEN');
  const readOnly = ['context','search','feedback','resume'].includes(cmd) || cmd==='checkpoint' && !file;
  let body;
  if (readOnly) {
    if (positionals.length > (cmd==='search'?2:1) || Object.keys(values).length) throw Error('读取操作参数过多');
    if (cmd==='search') {
      if (!file?.trim()) throw Error('缺少检索词');
      url.searchParams.set('memory',file);
    } else if (cmd!=='context') url.pathname += cmd==='feedback'?'/feedback':'/checkpoint';
  } else {
    if (!['proposal','document-draft','progress','checkpoint','submit'].includes(cmd) || positionals.length!==4)
      throw Error('用法：操作 UTF-8文件 幂等键 基线版本 [--seq 序号] [--kit 资料版本] [--draft 草稿文件] [--tests 验证文件] [--summary 摘要]');
    body={base:integer(base),key,text:await read(file)};
    if (cmd==='proposal' || cmd==='document-draft') body.action=cmd;
    else url.pathname+='/'+cmd;
    if (values.seq!==undefined) body.seq=integer(values.seq);
    if (values.kit!==undefined) body.kitRevision=integer(values.kit);
    if (values.draft!==undefined) body.draft=await read(values.draft);
    if (values.tests!==undefined) body.tests=await read(values.tests);
    if (values.summary!==undefined) body.summary=values.summary;
  }
  const response=await fetch(url,{
    method:body?'POST':'GET',redirect:'error',signal:AbortSignal.timeout(30000),
    headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},
    body:body && JSON.stringify(body)
  });
  const result=await response.json().catch(()=>({error:'工作台未返回 JSON，请检查客户端连接'}));
  if (!response.ok || result.error) throw Error(response.status+' '+result.error);
  console.log(JSON.stringify(result,null,2));
}
run().catch(error=>{ console.error(error.message); process.exitCode=1; });
