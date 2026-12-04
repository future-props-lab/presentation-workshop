// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {SharedFileBrowser,type FileBrowserAdapter,type FileBrowserPage} from '@fpl/core-ui/files';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('discards the previous account browse result after a scope change',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 const reads:Array<{signal:AbortSignal;resolve:(page:FileBrowserPage)=>void}>=[];
 const adapter:FileBrowserAdapter={id:'replaceable',request:vi.fn(),projects:async()=>[],upload:vi.fn(),browse:(_location,signal)=>new Promise(resolve=>reads.push({signal:signal!,resolve}))};
 const page=(name:string):FileBrowserPage=>({breadcrumbs:[],items:[{key:name,id:name,name,type:'file',source:'application',mimeType:'text/plain',kind:'text',size:1}]});
 try{
  await act(async()=>{root.render(<SharedFileBrowser adapter={adapter} scopeKey="account-a"/>);});
  expect(reads).toHaveLength(1);
  await act(async()=>{root.render(<SharedFileBrowser adapter={adapter} scopeKey="account-b"/>);});
  expect(reads[0].signal.aborted).toBe(true);
  await act(async()=>{reads[1].resolve(page('current-account.txt'));});
  await act(async()=>{reads[0].resolve(page('previous-account.txt'));});
  expect(host.textContent).toContain('current-account.txt');
  expect(host.textContent).not.toContain('previous-account.txt');
 }finally{await act(async()=>root.unmount());host.remove();}
});
it('uses and releases the provider media lease when the browser scope ends',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host),dispose=vi.fn();
 const item={key:'secured',id:'secured',name:'secured.png',type:'file' as const,source:'application' as const,mimeType:'image/png',kind:'image',size:1,contentUrl:'/private/content'};
 const resolveMedia=vi.fn(async()=>({url:'blob:provider-preview',dispose}));
 const adapter:FileBrowserAdapter={id:'secured',request:vi.fn(),projects:async()=>[],upload:vi.fn(),browse:async()=>({items:[item],breadcrumbs:[]}),resolveMedia};
 try{
  await act(async()=>{root.render(<SharedFileBrowser adapter={adapter} scopeKey="owner"/>);});
  expect(resolveMedia).toHaveBeenCalledWith(item,'thumbnail',expect.any(AbortSignal));
  expect(host.querySelector('img')?.getAttribute('src')).toBe('blob:provider-preview');
 }finally{await act(async()=>root.unmount());host.remove();}
 expect(dispose).toHaveBeenCalledTimes(1);
});
