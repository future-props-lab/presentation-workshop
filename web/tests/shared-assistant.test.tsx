// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {AssistantMediaProvider,GeneratedImageCard,type AssistantMediaPort} from '@fpl/core-ui/assistant-ui';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('aborts old account media and discards a late result when the transport changes',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 const create=vi.fn(()=> 'blob:current-account'),revoke=vi.fn();
 const previousCreate=URL.createObjectURL,previousRevoke=URL.revokeObjectURL;
 URL.createObjectURL=create;URL.revokeObjectURL=revoke;
 let resolveOld!:(value:Blob)=>void,oldSignal!:AbortSignal;
 const old:AssistantMediaPort={readBlob:(_path,{signal})=>{oldSignal=signal;return new Promise(resolve=>{resolveOld=resolve;});}};
 const current:AssistantMediaPort={readBlob:vi.fn(async()=>new Blob(['current'],{type:'image/png'}))};
 const generation={item_id:'image-1',status:'completed' as const,image:{kind:'outputs' as const,name:'result.png',bytes:7,width:1,height:1,sha256:'0'.repeat(64),mime_type:'image/png' as const}};
 const render=(port:AssistantMediaPort)=><AssistantMediaProvider port={port}><GeneratedImageCard generation={generation} conversationId="same-id"/></AssistantMediaProvider>;
 try{
  await act(async()=>{root.render(render(old));});
  expect(oldSignal.aborted).toBe(false);
  await act(async()=>{root.render(render(current));});
  expect(oldSignal.aborted).toBe(true);
  await act(async()=>{resolveOld(new Blob(['old']));});
  expect(create).toHaveBeenCalledTimes(1);
  expect(host.querySelector('img')?.getAttribute('src')).toBe('blob:current-account');
  expect(current.readBlob).toHaveBeenCalledWith('/v1/amadeus/conversations/same-id/files/outputs/result.png',expect.objectContaining({signal:expect.any(AbortSignal)}));
 }finally{await act(async()=>root.unmount());host.remove();URL.createObjectURL=previousCreate;URL.revokeObjectURL=previousRevoke;}
 expect(revoke).toHaveBeenCalledWith('blob:current-account');
});
