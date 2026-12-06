import {execFile} from 'node:child_process';
import {promisify} from 'node:util';
import {createRequire} from 'node:module';
import {readFile} from 'node:fs/promises';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {createHash} from 'node:crypto';
const {test,expect}=createRequire(new URL('../web/package.json',import.meta.url))('@playwright/test');
const repo=fileURLToPath(new URL('../',import.meta.url)),sha=b=>createHash('sha256').update(b).digest('hex');
test('original local entry, historical originals and native editor',async({page,context},info)=>{
 info.annotations.push({type:'twp',description:'local-source.usable'});
 const runtimeFile=process.env.FPL_SOURCE_RUNTIME||resolve(repo,'.runtime/local-source.json'),q=JSON.parse(await readFile(runtimeFile,'utf8')),base=`http://127.0.0.1:${q.application_port}`;
 const publication=JSON.parse(await readFile(resolve(q.application_root,'source-publication.json'),'utf8'));
 const provider=JSON.parse(await readFile(resolve(q.application_root,'application-source-publication.json'),'utf8'));
 const report={checks:[],pageErrors:[],badResponses:[],modelsCalled:0,versions:{binarySHA256:sha(await readFile(q.application_binary)),coreMode:q.version===2?'embedded':'external-migration',...(q.core_binary?{coreBinarySHA256:sha(await readFile(q.core_binary))}:{}),webManifestSHA256:sha(await readFile(resolve(q.web_root,'.vite/manifest.json')))}};
 page.on('pageerror',e=>report.pageErrors.push(e.message));page.on('response',r=>{if(r.status()>=400&&new URL(r.url()).pathname.startsWith('/v1/'))report.badResponses.push({status:r.status(),path:new URL(r.url()).pathname.replace(/[a-f0-9-]{20,}/g,'<id>')})});
 page.on('request',r=>{if(r.method()==='POST'&&/\/(image-generations|video-generations|audio-generations|generation-batches)/.test(r.url()))report.modelsCalled++});
 const shot=async name=>info.attach(name,{body:await page.screenshot({fullPage:true}),contentType:'image/png'});
 const readyEditor=async()=>{await expect(page.getByLabel('文稿名称',{exact:true})).toBeVisible();await expect(page.locator('.presentation-save-state')).toHaveText('已保存');await expect(page.locator('.presentation-reconstruction').getByText('加载图片…',{exact:true})).toHaveCount(0,{timeout:120000});};
 const closeSession=async()=>page.evaluate(async()=>{const r=await fetch('/v1/auth/me');if(!r.ok)return;const me=await r.json(),request={scope:JSON.stringify(['dsh-presentation-workshop',me.user.id]),pending:[]};window.dispatchEvent(new CustomEvent('fpl:close-editor-session',{detail:request}));await Promise.all(request.pending)});
 const restart=async()=>{const run=promisify(execFile);await run(process.execPath,[resolve(repo,q.version===2?'scripts/application.mjs':'scripts/local-source.mjs'),'stop','--runtime',runtimeFile],{cwd:repo,timeout:240000});await run(process.execPath,[resolve(repo,q.version===2?'scripts/application.mjs':'scripts/local-source.mjs'),'start','--runtime',runtimeFile],{cwd:repo,timeout:240000});};
 let savedPath,savedValue,savedURL;
 const get=async path=>{const r=await context.request.get(base+path,{timeout:120000});expect(r.status(),path).toBe(200);return r};
 try{
  await test.step('Use the original local entry and verify account and source scope',async()=>{
   await page.goto(base+'/__desktop/entry');await expect(page.getByRole('button',{name:'本地进入',exact:true})).toBeVisible();await shot('local-entry');
   const login=page.waitForResponse(r=>new URL(r.url()).pathname==='/v1/app/local-session');await page.getByRole('button',{name:'本地进入',exact:true}).click();expect((await login).status()).toBe(200);await expect(page.getByRole('heading',{name:'我的演示文稿',exact:true})).toBeVisible();await expect(page).toHaveURL(base+'/apps/presentation-workshop');
   const me=await(await get('/v1/auth/me')).json();expect(me.user.id).toBe(publication.account_id);expect(publication.scope).toBe('presentation');await get('/v1/core/model-providers');report.checks.push('original identity, local desktop entry and original model catalogue');
   await page.goto(base+'/apps/presentation-workshop');await page.waitForLoadState('domcontentloaded');await page.evaluate(()=>document.fonts.ready);await shot('original-library');
  });
  await test.step('Open real original bytes through the authenticated provider',async()=>{
   const original=provider.Originals.find(x=>x.ByteSize>0&&x.ByteSize<8*1024*1024);expect(original).toBeTruthy();const r=await get(`/v1/files/${original.AssetID}/content`);expect(sha(await r.body())).toBe(original.ContentSHA256);report.checks.push('historical original full digest');
  });
  await test.step('Open a preserved editable native deck without changing it',async()=>{
 const list=await(await get('/v1/presentation-workshop/projects')).json();expect(list.items.length).toBeGreaterThan(0);const project=list.items.find(x=>!x.title.startsWith('本机迁入验收'));const deck=await(await get(`/v1/presentation-workshop/projects/${project.id}`)).json();expect(deck.document.slides.length).toBeGreaterThan(0);const before=sha(Buffer.from(JSON.stringify(deck.document)));report.originalProjects=list.total;report.originalSlides=deck.document.slides.length;
 await page.goto(`${base}/apps/presentation-workshop/projects/${project.id}`);await expect(page.getByRole('button',{name:'新建幻灯片',exact:true})).toBeVisible();await page.waitForLoadState('domcontentloaded');await page.evaluate(()=>document.fonts.ready);await readyEditor();await shot('historical-native-slides');const after=await(await get(`/v1/presentation-workshop/projects/${project.id}`)).json();expect(sha(Buffer.from(JSON.stringify(after.document)))).toBe(before);report.checks.push('native historical slides and editable elements');
});

  await test.step('Create a separate native deck, add a slide and save notes through the UI',async()=>{
   await page.goto(base+'/apps/presentation-workshop');await page.getByRole('button',{name:'新建演示文稿',exact:true}).click();const title='本机迁入验收 '+new Date().toISOString();await page.getByLabel('文稿名称',{exact:true}).fill(title);const created=page.waitForResponse(r=>r.request().method()==='POST'&&new URL(r.url()).pathname==='/v1/presentation-workshop/projects');await page.getByRole('button',{name:'确认',exact:true}).click();const p=await(await created).json();expect(p.id).toBeTruthy();
   await page.getByRole('button',{name:'新建幻灯片',exact:true}).first().click();await page.getByRole('button',{name:/^演示者备注/}).click();await page.getByLabel('演示者备注',{exact:true}).fill('原账号迁入后的独立验收备注');await page.getByRole('button',{name:'保存文稿',exact:true}).click();
   savedPath=`/v1/presentation-workshop/projects/${p.id}`;await expect.poll(async()=> (await(await get(savedPath)).json()).document.slides.length).toBe(2);const saved=await(await get(savedPath)).json();expect(JSON.stringify(saved.document)).toContain('原账号迁入后的独立验收备注');savedValue=saved.document;savedURL=page.url();report.checks.push('created own native deck, added editable slide and saved notes');
   await page.getByRole('button',{name:'从头放映',exact:true}).click();await expect(page.getByRole('dialog',{name:'幻灯片放映',exact:true})).toBeVisible();await shot('native-slide-playback');await page.getByRole('button',{name:'退出放映',exact:true}).click();
   const downloading=page.waitForEvent('download',{timeout:180000});await page.getByRole('button',{name:'导出 PPTX',exact:true}).click();const download=await downloading;expect(await download.failure()).toBeNull();const path=info.outputPath('new-native-deck.pptx');await download.saveAs(path);const bytes=await readFile(path);expect(bytes.subarray(0,2).toString()).toBe('PK');await info.attach('editable-pptx',{path,contentType:'application/vnd.openxmlformats-officedocument.presentationml.presentation'});report.pptxSHA256=sha(bytes);await page.getByRole('button',{name:'完成',exact:true}).click();report.checks.push('native slideshow preview and actual PPTX download');await shot('new-project-saved');
  });
  await test.step('Inspect the editor in both themes and both viewport sizes',async()=>{
   for(const [width,height,theme] of [[1440,1000,'light'],[1440,1000,'dark'],[390,844,'dark'],[390,844,'light']]){
    await page.setViewportSize({width,height});await page.evaluate(theme=>{localStorage.setItem('future_props_theme',theme)},theme);await readyEditor();await closeSession();await page.reload();await page.waitForLoadState('domcontentloaded');await page.evaluate(()=>document.fonts.ready);await expect(page.locator('html')).toHaveAttribute('data-theme',theme);await readyEditor();await shot(`${width}-${theme}`);
    expect(await page.locator('body').evaluate(e=>e.scrollWidth<=Math.max(e.clientWidth,window.innerWidth)+2)).toBe(true);
   }
   report.checks.push('native editor wide/narrow and light/dark');
  });
  await test.step('Keep the saved edit through reload and a normal same-root service restart',async()=>{
   await readyEditor();await closeSession();await page.reload();await page.waitForLoadState('domcontentloaded');await page.evaluate(()=>document.fonts.ready);await readyEditor();expect((await(await get(savedPath)).json()).document).toEqual(savedValue);await closeSession();await page.goto('about:blank');await restart();await page.goto(savedURL);await page.waitForLoadState('domcontentloaded');await page.evaluate(()=>document.fonts.ready);expect((await(await get(savedPath)).json()).document).toEqual(savedValue);await readyEditor();await shot('after-normal-restart');report.checks.push('reload and public CLI same-root stop/start preserved new content');
  });
  expect(report.pageErrors).toEqual([]);expect(report.badResponses).toEqual([]);expect(report.modelsCalled).toBe(0);
 }finally{
  await page.evaluate(async()=>{const r=await fetch('/v1/auth/me');if(!r.ok)return;const me=await r.json(),request={scope:JSON.stringify(['dsh-presentation-workshop',me.user.id]),pending:[]};window.dispatchEvent(new CustomEvent('fpl:close-editor-session',{detail:request}));await Promise.all(request.pending)}).catch(()=>{});
  await info.attach('acceptance-summary',{body:Buffer.from(JSON.stringify(report,null,2)),contentType:'application/json'});
 }
});
