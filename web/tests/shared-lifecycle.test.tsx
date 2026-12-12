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
 try{
  await act(async()=>{root.render(<StrictMode><EditorSessionProvider application="A" scope={editorSessionScope('A','owner')} port={portA}><Editor save={saveA}/></EditorSessionProvider><EditorSessionProvider application="B" scope={editorSessionScope('B','owner')} port={portB}><Editor save={saveB}/></EditorSessionProvider></StrictMode>);});
  const idleId=getEditorSessionId('B');expect(idleId).toBeTruthy();
  const previous=getEditorSessionId('A');expect(previous).toBeTruthy();
  await act(async()=>{const resume=await closeEditorSession(editorSessionScope('A','owner'));await resume();});
  expect(saveA).toHaveBeenCalledTimes(1);expect(saveB).not.toHaveBeenCalled();expect(getEditorSessionId('A')).not.toBe(previous);
  stateA={phase:'saving',operation:'stop'};
  await act(async()=>{
   await vi.waitFor(()=>expect(callsA.some(call=>call.saved===true&&call.operation==='stop')).toBe(true), {timeout: 3000});
  });
  expect(callsB.some(call=>call.saved===true&&call.operation)).toBe(false);
  expect(getEditorSessionId('B')).toBe(idleId);
  expect(callsB.some(call=>call.close)).toBe(false);
  expect(saveB).not.toHaveBeenCalled();
  await act(async()=>{await closeEditorSession(editorSessionScope('B','owner'));});
  expect(saveB).toHaveBeenCalledTimes(1);
  expect(callsB.filter(call=>call.close)).toEqual([{id:idleId,close:true,saved:true}]);
 }finally{await act(async()=>root.unmount());host.remove();}
 expect(getEditorSessionId('A')).toBeUndefined();expect(getEditorSessionId('B')).toBeUndefined();
});
