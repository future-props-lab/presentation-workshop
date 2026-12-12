// @vitest-environment jsdom
import {act,StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {EditorSessionProvider,useEditorSave,editorSessionScope,closeEditorSession,getEditorSessionId,type EditorSessionState} from '@fpl/core-ui/lifecycle';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('public provider isolates application/account save callbacks and rotates a closed StrictMode lease',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 const callsA:any[]=[],callsB:any[]=[],saveA=vi.fn(async()=>{}),saveB=vi.fn(async()=>{});
 let stateA:EditorSessionState={phase:'idle',operation:''};
 const port=(application:string,calls:any[])=>({inspect:async()=>({supported:true,serviceScope:application}),poll:async(input:any)=>{calls.push(input);return application==='A'?stateA:{phase:'idle' as const,operation:''};}});
 const portA=port('A',callsA),portB=port('B',callsB);
 function Editor({save}:{save:()=>Promise<void>}){useEditorSave(save);return <p>editor</p>;}
 // Completion waits for the provider's passive effect. Let act commit the
 // saved tree before awaiting the close receipt and resuming the lease.
 async function close(application:string) {
  let closing!:ReturnType<typeof closeEditorSession>;
  await act(async()=>{
   closing=closeEditorSession(editorSessionScope(application,'owner'));
   await vi.advanceTimersByTimeAsync(100);
  });
  return closing;
 }
 vi.useFakeTimers();
 try{
  await act(async()=>{root.render(<StrictMode><EditorSessionProvider application="A" scope={editorSessionScope('A','owner')} port={portA}><Editor save={saveA}/></EditorSessionProvider><EditorSessionProvider application="B" scope={editorSessionScope('B','owner')} port={portB}><Editor save={saveB}/></EditorSessionProvider></StrictMode>);});
  const idleId=getEditorSessionId('B');expect(idleId).toBeTruthy();
  const previous=getEditorSessionId('A');expect(previous).toBeTruthy();
  const resume=await close('A');
  await act(async()=>{await resume();});
  expect(saveA).toHaveBeenCalledTimes(1);expect(saveB).not.toHaveBeenCalled();expect(getEditorSessionId('A')).not.toBe(previous);
  stateA={phase:'saving',operation:'stop'};
  await act(async()=>{await vi.advanceTimersByTimeAsync(500);});
  expect(callsA.some(call=>call.saved===true&&call.operation==='stop')).toBe(true);
  expect(callsB.some(call=>call.saved===true&&call.operation)).toBe(false);
  expect(getEditorSessionId('B')).toBe(idleId);
  expect(callsB.some(call=>call.close)).toBe(false);
  expect(saveB).not.toHaveBeenCalled();
  await close('B');
  expect(saveB).toHaveBeenCalledTimes(1);
  expect(callsB.filter(call=>call.close)).toEqual([{id:idleId,close:true,saved:true}]);
 }finally{vi.useRealTimers();await act(async()=>root.unmount());host.remove();}
 expect(getEditorSessionId('A')).toBeUndefined();expect(getEditorSessionId('B')).toBeUndefined();
});
