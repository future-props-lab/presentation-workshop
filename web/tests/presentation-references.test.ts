import {expect,it} from 'vitest';
import {presentationAssetIds} from '../src/platform/presentationReferences';
import type {Deck} from '../src/features/presentation-workshop/types';
it('keeps archived slide images, video posters, paint and pinned/effective template references',()=>{
 const deck={slides:[{image_asset_id:'slide-image',reference:{asset_id:'archive'},background_style:{asset_id:'slide-background'},elements:[{kind:'video',asset_id:'video',media:{poster_asset_id:'poster'},paint:{asset_id:'paint'}}]}],template:{snapshot:{global_scene:{elements:[{asset_id:'global'}]},fixed:[{asset_id:'fixed'}],layouts:{cover:{background_asset_id:'pinned-background',scene:{elements:[{asset_id:'scene'}]},defaults:{elements:[{asset_id:'default'}]}}}}},template_overrides:{layouts:{cover:{background_asset_id:'effective-background'}}},metadata:{asset_id:'unrelated'}} as unknown as Deck;
 expect([...presentationAssetIds(deck)].sort()).toEqual(['archive','default','effective-background','fixed','global','paint','pinned-background','poster','scene','slide-background','slide-image','video']);
});
it('does not publish dormant overrides after detaching a template',()=>{
 const deck={slides:[],template:null,template_overrides:{layouts:{cover:{background_asset_id:'inactive'}}}} as unknown as Deck;
 expect([...presentationAssetIds(deck)]).toEqual([]);
});
