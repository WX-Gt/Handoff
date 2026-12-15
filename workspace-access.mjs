import {DatabaseSync} from 'node:sqlite';
import {mkdirSync,realpathSync,writeFileSync,rmSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {createInterface} from 'node:readline/promises';
import {fileURLToPath} from 'node:url';

const [mode,id,action='allow',suite='none']=process.argv.slice(2);
if(!['solo','team'].includes(mode)||!/^[a-f0-9]{32}$/.test(id)||!['allow','revoke','group','revoke-group'].includes(action)||!['none','go','node'].includes(suite)){
  throw Error("node workspace-access.mjs <solo|team> <任务 ID> [allow|revoke|group|revoke-group] [none|go|node]");
}
const dir=resolve(fileURLToPath(new URL('.',import.meta.url)), process.env.HANDOFF_DATA || (mode==='solo'?'data-solo':'data-sim'));
const grants=join(dir,'workspace-access'), file=join(grants,id+'.json');
if(action==='revoke'){
  rmSync(file,{force:true});
  console.log('已撤销任务授权。');
}else{
  const db=new DatabaseSync(join(dir,'tasks.db'),{readOnly:true});
  const row=db.prepare('SELECT payload FROM tasks WHERE id=?').get(id);
  if(!row)throw Error('请核对任务 ID 和服务数据目录');
  const parent=JSON.parse(row.payload);
  const group=action==='group'||action==='revoke-group';
  if(group&&parent.dispatchId!==id)throw Error('请使用调度目标的编号');
  const jobs=group?db.prepare("SELECT payload FROM tasks WHERE json_extract(payload,'$.dispatchId')=? AND json_extract(payload,'$.parent')=?").all(id,id).map(r=>JSON.parse(r.payload)):[parent];
  db.close();
  const pending=[];
  for(const task of jobs){
  if(!/^[a-f0-9]{32}$/.test(task.id)||task.projectId!==parent.projectId)throw Error('任务范围有变化');
  if(action==='revoke-group'){rmSync(join(grants,task.id+'.json'),{force:true});continue}
  if(group&&(!task.owner||!task.plannedMode||task.agent==='external'||task.mergedAt))continue;
  const profile=task.execution;
  if(!task.owner||!profile?.root||task.agent==='external')throw Error('请先认领本机任务并配置项目目录');
  const root=realpathSync.native(profile.root);
  if(root.toLowerCase()!==resolve(profile.root).toLowerCase())throw Error('请选择真实项目目录，不能使用链接');
  const files=profile.resources.filter(r=>r.kind!=='access').map(r=>({path:r.path,write:r.kind==='source'&&!!r.write}));
  if(!files.length)throw Error('请先选择交接文件');
  const grant={remote:!!task.remote,task:task.id,owner:task.owner,project:task.projectId,version:profile.version,root,files,suite};
  pending.push({grant,task});
  }
  if(action==='revoke-group'){console.log('已撤销本组任务授权。');process.exit(0)}
  if(!pending.length)throw Error('本组没有需要授权的已认领任务');
  console.log('请逐项核对任务、负责人、项目路径与全部文件。仅授权可信项目。');
  for(const {grant,task} of pending)console.log(JSON.stringify({title:task.title,mode:task.plannedMode,...grant},null,2));
  if(pending.some(x=>x.task.remote))console.log('远程任务将把选定文件与项目记忆下发到对应成员设备及其模型，由发布人审核和合入。');
  console.log('文件会发送给模型，候选与变更内容对项目成员可见。授权在 24 小时后失效。');
  const input=createInterface({input:process.stdin,output:process.stdout});
  const choice=await input.question('输入 read 授权只读分析，输入 develop 同时允许开发及负责人确认写入，其他内容取消 > ');
  input.close();
  if(!['read','develop'].includes(choice.trim()))throw Error('已取消');
  mkdirSync(grants,{recursive:true});
  for(const {grant,task} of pending){
    const develop=choice.trim()==='develop'&&(!group||task.plannedMode==='develop');
    writeFileSync(join(grants,task.id+'.json'),JSON.stringify({...grant,develop,expires:Math.floor(Date.now()/1000)+86400}),{mode:0o600});
  }
  console.log('已授权，请返回任务页面继续。');
}
