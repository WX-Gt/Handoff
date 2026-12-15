import {spawn} from 'node:child_process';import {existsSync} from 'node:fs';import {fileURLToPath} from 'node:url';import {join} from 'node:path';
process.chdir(fileURLToPath(new URL('.',import.meta.url)));
const solo=process.argv.includes('--solo');
const data=process.env.HANDOFF_DATA||(solo?'data-solo':'data-sim');
const go=existsSync('.tools/go/bin/go.exe')?'.tools/go/bin/go.exe':'go';
const p=spawn(go,['run','.'],{stdio:'inherit',env:{...process.env,HANDOFF_TEAM:'1',HANDOFF_MODE:solo?'solo':'team',HANDOFF_DATA:data,HANDOFF_WRITEBACK_DIR:process.env.HANDOFF_WRITEBACK_DIR||join(data,'published'),HANDOFF_PORT:process.env.HANDOFF_PORT||(solo?'8769':'8768')}});
p.on('error',e=>{console.error(e.message);process.exitCode=1});p.on('exit',c=>process.exitCode=c??1);
