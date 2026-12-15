import assert from 'node:assert/strict';
import {chromium} from 'playwright-core';

// Run from TestGitPanelBrowser with an isolated server and a temporary checkout.
const [base,root]=process.argv.slice(2);
const browser=await chromium.launch({executablePath:process.env.HANDOFF_EDGE_EXE||'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'});
try{
 const page=await browser.newPage({viewport:{width:1440,height:900}});
 page.setDefaultTimeout(12000);
 const button=name=>page.getByRole('button',{name,exact:true});
 const r=await page.request.post(base+'/api/register',{data:{name:'演示',password:crypto.randomUUID()}});
 assert.equal(r.status(),200);
 await page.goto(base);
 await button('Git 代码管理').click();
 const panel=page.getByRole('dialog',{name:'Git 代码管理'});
 await button('选择文件夹并连接').click();
 await panel.getByText(root,{exact:true}).waitFor();
 await button('初始化本地仓库').click();
 await button('读取本机 GitHub 账号').click();
 await panel.getByLabel(/仓库名/).fill('demo');
 await button('创建私有仓库').click();
 const confirm=panel.getByRole('dialog',{name:'创建私有仓库'});
 await confirm.getByText('example/demo',{exact:true}).waitFor();
 if(process.env.HANDOFF_UI_CHECK==='1')await page.screenshot({path:'.tools/git-confirm.png'});
 await button('取消').click();
 await confirm.waitFor({state:'hidden'});
 await button('创建私有仓库').click();
 await button('确认创建私有仓库').click();
 await panel.getByText(/已连接 origin/).waitFor();
 await panel.getByLabel('README.md').check();
 await button('暂存所选 (1)').click();
 await button('查看暂存差异 (1)').click();
 await panel.locator('pre').filter({hasText:'test document'}).waitFor();
 if(await panel.getByLabel('署名',{exact:true}).count()){
   await panel.getByLabel('署名',{exact:true}).fill('Test');
   await panel.getByLabel('邮箱',{exact:true}).fill('demo@example.invalid');
 }
 await panel.getByLabel('提交说明').fill('测试首次提交');
 await button('提交暂存的 1 项').click();
 await panel.getByText('工作目录干净。').waitFor();
 assert.ok(await button('推送提交').isEnabled());
 await button('推送提交').click();
 await panel.getByRole('dialog',{name:'推送提交'}).getByText(/example\/demo/).waitFor();
 await page.keyboard.press('Escape');
 await button('关闭').click();
 await page.reload();
 await button('Git 代码管理').click();
 await panel.getByText('工作目录干净。').waitFor();
 await button('目录设置').click();
 await panel.getByText('受信任目录',{exact:true}).waitFor();
 if(process.env.HANDOFF_UI_CHECK==='1')await panel.screenshot({path:'.tools/git-panel.png'});
 await page.setViewportSize({width:390,height:844});
 assert.ok(await panel.evaluate(el=>el.scrollWidth<=el.clientWidth&&el.getBoundingClientRect().right<=innerWidth));
 await button('移除信任并断开').click();
 await panel.getByText('连接项目目录').waitFor();
}finally{await browser.close()}
