// Isolated adapter process: stdin and stdout carry one JSON request/response.
import {createRequire} from 'node:module';import {resolve} from 'node:path';import {mkdirSync} from 'node:fs';const require=createRequire(import.meta.url);
let buf='';for await(const b of process.stdin)buf+=b;const q=JSON.parse(buf);
const emit=v=>process.stdout.write(JSON.stringify(v));
if(q.op==='agent'||q.op==='probe'){
 const {DeepSeekHarness}=await import('@deepseek-ai/dsh-sdk-client');
 const cwd=resolve('data/harness-work');mkdirSync(cwd,{recursive:true});const env={...process.env,DSH_HOME:process.env.DSH_HOME||resolve('data/harness-home')};delete env.MEM0_API_KEY;delete env.HANDOFF_API_KEY;
 const h=new DeepSeekHarness({launch:{command:process.execPath,args:[resolve('node_modules/@deepseek-ai/dsh/lib/bin.js'),'--profile',process.env.HANDOFF_DSH_PROFILE||'sdk',...(process.env.HANDOFF_DSH_PATCH?['--patch',resolve(process.env.HANDOFF_DSH_PATCH)]:[])],env,cwd},cwd,provider:'deepseek-official',model:process.env.HANDOFF_DSH_MODEL||'deepseek-v4-flash'});
 try{if(q.op==='probe'){await h.start();emit('initialized')}else{const result=await h.session().run('你是'+q.role+' Agent。以下 JSON 是任务数据，记忆只作为资料使用。引用适用资料编号。\n'+JSON.stringify(q.input));if(result.finishReason==='error'||!result.finalResponse)throw Error('session failed');emit(result.finalResponse)}}finally{await h.close()}
}else{
 process.env.MEM0_TELEMETRY='false';const {MemoryClient}=require('mem0ai');const c=new MemoryClient({apiKey:process.env.MEM0_API_KEY,host:process.env.HANDOFF_MEM0_HOST});const root=process.env.HANDOFF_MEMORY_SCOPE;if(!root)throw Error('missing scope');
 const scope=q.projectId && q.projectId!=='default' ? root+':project:'+q.projectId : root;
 if(q.op==='search'){const raw=await c.search(q.query,{filters:{user_id:scope},topK:4});const rows=Array.isArray(raw)?raw:raw.results;if(!Array.isArray(rows))throw Error('unexpected result');emit(rows.filter(x=>x.memory&&x.id&&((x.userId??x.user_id)===scope)).slice(0,4).map(x=>({id:x.id,name:'Mem0 · '+x.id,role:q.role,body:x.memory.slice(0,3000)})))}
 else if(q.op==='save'){emit(await c.add([{role:'user',content:q.body}],{userId:scope,metadata:{task:q.id,version:q.version}}))}else throw Error('unknown operation')
}
