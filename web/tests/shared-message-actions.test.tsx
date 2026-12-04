// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {useMessageActions} from '@fpl/core-ui/assistant-ui';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('keeps new conversation selection when an earlier fork finishes',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 let state!:ReturnType<typeof useMessageActions>,finish!:()=>void;
 const onFork=vi.fn(()=>new Promise<void>(resolve=>{finish=resolve;}));
 const detail=(id:string)=>({conversation:{id,title:id,model_id:null,revision:0,created_at:'',updated_at:''},messages:[{id:id+'-message',role:'user',content:id,references:[],created_at:''}],actions:[]});
 function Harness({id}:{id:string}){state=useMessageActions({detail:detail(id),busy:false,writable:true,frame:{current:host},onPin:async()=>{},onFork});return null;}
 try{
  await act(async()=>{root.render(<Harness id="a"/>);});
  await act(async()=>{state.askFork('a-message');});
  let pending!:Promise<void>;
  await act(async()=>{pending=state.confirmFork();void state.confirmFork();});
  expect(onFork).toHaveBeenCalledTimes(1);
  await act(async()=>{root.render(<Harness id="b"/>);});
  await act(async()=>{state.select(['b-message']);});
  await act(async()=>{finish();await pending;});
  expect(state.selected.map(m=>m.id)).toEqual(['b-message']);
  expect(state.pendingFork).toBe(false);
 }finally{await act(async()=>root.unmount());host.remove();}
});
