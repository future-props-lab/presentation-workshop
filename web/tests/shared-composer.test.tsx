// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {ComposerActions,type ComposerActionControls} from '@fpl/core-ui/assistant-ui';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('accepts independent controls and permits insertion only into the active conversation',()=>{
 const host=document.createElement('div');document.body.append(host);const root=createRoot(host);
 const send=vi.fn(),stop=vi.fn();
 const controls:ComposerActionControls={busy:true,activeRun:{conversation_id:'a'},canInsert:true,inserting:false,stopping:false,submitting:false,importing:false,draft:'follow up',references:[],detail:{conversation:{id:'b'}},send,stop};
 try{
  act(()=>root.render(<ComposerActions controls={controls}/>));
  const insert=()=>host.querySelector<HTMLButtonElement>('[aria-label="插入"]')!;
  expect(insert().disabled).toBe(true);
  act(()=>host.querySelector<HTMLButtonElement>('[aria-label="停止"]')!.click());expect(stop).toHaveBeenCalledTimes(1);expect(stop).toHaveBeenCalledWith();expect(send).not.toHaveBeenCalled();
  act(()=>root.render(<ComposerActions controls={{...controls,detail:{conversation:{id:'a'}}}}/>));
  expect(insert().disabled).toBe(false);act(()=>insert().click());expect(send).toHaveBeenCalledTimes(1);
 }finally{act(()=>root.unmount());host.remove();}
});
