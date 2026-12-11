// @vitest-environment jsdom
import {act,StrictMode} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {EditorSessionProvider,useEditorSave,editorSessionScope,closeEditorSession,getEditorSessionId,type EditorSessionState} from '@fpl/core-ui/lifecycle';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
const settle=async()=>{await new Promise(resolve=>setTimeout(resolve,90));};
it('public provider isolates application/account save callbacks and rotates a closed StrictMode lease',async()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 const callsA:any[]=[],callsB:any[]=[],saveA=vi.fn(async()=>{}),saveB=vi.fn(async()=>{});
 let stateA:EditorSessionState={phase:'idle',operation:''};
 const port=(application:string,calls:any[])=>({inspect:async()=>({supported:true,serviceScope:application}),poll:async(input:any)=>{calls.push(input);return application==='A'?stateA:{phase:'idle' as const,operation:''};}});
 const portA=port('A',callsA),portB=port('B',callsB);
 function Editor({save}:{save:()=>Promise<void>}){useEditorSave(save);return <p>editor</p>;}
 try{
  await act(async()=>{root.render(<StrictMode><EditorSessionProvider application="A" scope={editorSessionScope('A','owner')} port={portA}><Editor save={saveA}/></EditorSessionProvider><EditorSessionProvider application="B" scope={editorSessionScope('B','owner')} port={portB}><Editor save={saveB}/></EditorSessionProvider></StrictMode>);await settle();});
  const previous=getEditorSessionId('A');expect(previous).toBeTruthy();
  await act(async()=>{const resume=await closeEditorSession(editorSessionScope('A','owner'));await resume();});
  expect(saveA).toHaveBeenCalledTimes(1);expect(saveB).not.toHaveBeenCalled();expect(getEditorSessionId('A')).not.toBe(previous);
  stateA={phase:'saving',operation:'stop'};
  await act(async()=>{await new Promise(resolve=>setTimeout(resolve,550));});
  expect(callsA.some(call=>call.saved===true&&call.operation==='stop')).toBe(true);
  expect(callsB.some(call=>call.saved===true&&call.operation)).toBe(false);
  expect(callsB.some(call=>call.close&&call.saved===true)).toBe(true);
 }finally{await act(async()=>root.unmount());host.remove();}
 expect(getEditorSessionId('A')).toBeUndefined();expect(getEditorSessionId('B')).toBeUndefined();
});
