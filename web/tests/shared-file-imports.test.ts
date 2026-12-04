// @vitest-environment jsdom
import {expect,it,vi} from 'vitest';
import {createFileBrowserAdapter} from '@fpl/core-ui/files';
it('preserves A recovery identity while B imports the same archive in the same tab',async()=>{
 sessionStorage.clear();
 const ids:string[]=[],abort=new AbortController();let calls=0;
 const request=vi.fn(async(_path:string,init?:RequestInit)=>{
  ids.push((init?.body as FormData).get('request_id') as string);
  if(++calls===1){abort.abort();throw new DOMException('lost response','AbortError');}
  return Response.json({files:1,folders:0});
 });
 const base=createFileBrowserAdapter({id:'presentation-workshop',request,projects:async()=>[],projectFiles:{browse:async()=>({items:[],breadcrumbs:[]})}});
 const accountA=base.forScope!({accountId:'account-a',serviceOrigin:'http://127.0.0.1:9001'});
 const accountB=base.forScope!({accountId:'account-b',serviceOrigin:'http://127.0.0.1:9001'});
 const otherService=base.forScope!({accountId:'account-a',serviceOrigin:'http://127.0.0.1:9002'});
 const file=new File(['same archive'],'example.zip',{lastModified:123});
 try{
  await expect(accountA.importArchive!(file,{source:'core'},abort.signal)).rejects.toThrow();
  await accountB.importArchive!(file,{source:'core'},new AbortController().signal);
  await otherService.importArchive!(file,{source:'core'},new AbortController().signal);
  await accountA.importArchive!(file,{source:'core'},new AbortController().signal);
  expect(ids[3]).toBe(ids[0]);expect(ids[1]).not.toBe(ids[0]);expect(ids[2]).not.toBe(ids[0]);
  expect(sessionStorage.length).toBe(0);
  await expect(base.importArchive!(file,{source:'core'},new AbortController().signal)).rejects.toThrow('账号与服务范围');
  expect(request).toHaveBeenCalledTimes(4);
 }finally{sessionStorage.clear();}
});
