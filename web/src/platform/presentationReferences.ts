import type {Deck,SlideElement} from "@features/presentation-workshop/types";
import {effectiveDefinition} from "@features/presentation-workshop/master/model";

/** Presentation-owned projection matching document.References; shared UI receives IDs only. */
export function presentationAssetIds(deck:Deck):Set<string>{
  const ids=new Set<string>();
  const add=(id:string|null|undefined)=>{if(id)ids.add(id);};
  const elements=(values:SlideElement[]|undefined)=>{
    for(const element of values??[]){add(element.asset_id);add(element.media?.poster_asset_id);add(element.paint?.asset_id);}
  };
  if(deck.template){
    for(const definition of [deck.template.snapshot,effectiveDefinition(deck)]){
      if(!definition)continue;
      elements(definition.global_scene?.elements);
      for(const layout of Object.values(definition.layouts??{})){
        add(layout.background_asset_id);elements(layout.scene?.elements);elements(layout.defaults?.elements);
      }
      for(const fixed of definition.fixed??[])add(fixed.asset_id);
    }
  }
  for(const slide of deck.slides){
    add(slide.reference?.asset_id);add(slide.image_asset_id);add(slide.background_style?.asset_id);elements(slide.elements);
  }
  return ids;
}
