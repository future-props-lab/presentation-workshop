// @vitest-environment jsdom
import {act} from 'react';
import {createRoot} from 'react-dom/client';
import {expect,it,vi} from 'vitest';
import {WorkshopShell,useSidebarLayout} from '@fpl/core-ui/shell';
Object.assign(globalThis,{IS_REACT_ACT_ENVIRONMENT:true});
it('isolates navigation and collapsed state between application shells',()=>{
 vi.stubGlobal('matchMedia',()=>({matches:false,addEventListener:vi.fn(),removeEventListener:vi.fn()}));
 localStorage.clear();
 const host=document.createElement('div');document.body.append(host);
 const root=createRoot(host),navigateA=vi.fn(),navigateB=vi.fn(),back=vi.fn();
 const icon=()=> <span>icon</span>;
 const module=(id:string)=>({definition:{id,name:id,icon},shellConfig:{subtitle:'project',navigation:[{page:'projects',label:'项目',icon,activePages:['projects']}]}});
 function State({id}:{id:string}){const state=useSidebarLayout();return <output data-state={id}>{String(state?.collapsed)}</output>;}
 try{
  act(()=>root.render(<><WorkshopShell module={module('A')} page="projects" navigate={navigateA} onBack={back}><State id="A"/></WorkshopShell><WorkshopShell module={module('B')} page="projects" navigate={navigateB} onBack={back}><State id="B"/></WorkshopShell></>));
  const shells=host.querySelectorAll('.workshop-shell');
  act(()=>shells[0].querySelector<HTMLButtonElement>('.workshop-navigation button')!.click());
  expect(navigateA).toHaveBeenCalledWith('projects');expect(navigateB).not.toHaveBeenCalled();
  act(()=>shells[0].querySelector<HTMLButtonElement>('.responsive-desktop-toggle')!.click());
  expect(host.querySelector('[data-state="A"]')!.textContent).toBe('true');
  expect(host.querySelector('[data-state="B"]')!.textContent).toBe('false');
  expect(localStorage.getItem('future-props-sidebar-A-collapsed')).toBe('true');
  expect(localStorage.getItem('future-props-sidebar-B-collapsed')).toBeNull();
  act(()=>shells[1].querySelector<HTMLButtonElement>('.workshop-back')!.click());
  expect(back).toHaveBeenCalledTimes(1);
 }finally{act(()=>root.unmount());host.remove();vi.unstubAllGlobals();localStorage.clear();}
});
