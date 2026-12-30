// Run against the actual rendered Go page. jsdom emulates DOM interactions;
// native Silo HTTP APIs are deliberately mocked.
const { JSDOM } = require("jsdom");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const {setTimeout:delay}=require("node:timers/promises");
(async()=>{
 const html=fs.readFileSync(process.env.MOVIE_NIGHT_TEST_HTML,"utf8");
 const origin="https://silo.example", root="/api/v2/plugin-content/plugins/42/";
 const dom=new JSDOM(html,{url:origin+root+"movie-night",runScripts:"outside-only"});
 const w=dom.window, $=id=>w.document.getElementById(id);
 let state={schema:1,family:[],picker:"",selected:null,history:[],can_undo:false,revision:0,csrf:"test-token"}, profile="p1", catalogReads=0, mutations=0;
 const film={type:"movie",title:"Heat",content_id:"movie:heat-1995",year:1995,runtime:170,overview:"Verified synopsis",poster_url:"/api/v2/artwork/x?sig=abc"};
 w.TextEncoder=TextEncoder;w.AbortSignal=AbortSignal;w.confirm=()=>true;w.setInterval=()=>0;w.HTMLElement.prototype.scrollIntoView=()=>{};
 w.HTMLDialogElement.prototype.showModal=function(){this.open=true};
 w.HTMLDialogElement.prototype.close=function(){this.open=false;this.dispatchEvent(new w.Event("close"))};
 w.fetch=async(input,options={})=>{
  const u=new URL(input,origin), path=u.pathname, headers=options.headers||{};
  const response=(body,status=200)=>({ok:status<400,status,json:async()=>structuredClone(body)});
  if(path===root+"movie-night-context")return response({account_id:"7",profile_id:profile});
  if(path===root+"movie-night-state"){assert.equal(headers.Authorization,undefined);return response(state);}
  if(path===root+"movie-night-action"){
   assert.equal(headers.Authorization,undefined);assert.equal(options.method,"POST"); const a=JSON.parse(options.body);
   assert.equal(a.csrf,"test-token");
   if(a.revision!==state.revision)return response({error:"Conflict"},409);
   mutations++;
   switch(a.action){
    case "configure":state.family=a.family;state.picker=a.family[0];break;
    case "select":state.selected=a.movie;state.can_undo=false;break;
    case "watched":state.history.unshift({picker:state.picker,movie:state.selected,watched_at:new Date().toISOString()});state.selected=null;state.picker=state.family[1];state.can_undo=true;break;
    case "undo":{const e=state.history.shift();state.selected=e.movie;state.picker=e.picker;state.can_undo=false;break;}
    default:throw Error("unexpected action");
   }
   state.revision++;
   return response(state);
  }
  assert.equal(headers.Authorization,"Bearer sa_demo_key");assert.equal(headers["X-Profile-Id"],"p1");assert.equal(options.credentials,"omit");
  if(path==="/api/v2/account/me")return response({id:"7"});
  if(path==="/api/v2/catalog"){catalogReads++;return response({items:[film],total:1,page:{has_more:false}});}
  if(path==="/api/v2/catalog/items/movie:heat-1995")return response(film);
  throw Error("unexpected "+path);
 };
 const wait=async(fn,description)=>{
  for(let i=0;i<100;i++){if(fn())return;await delay(10);}
  throw Error("Timed out: "+description+" ("+$("household-status").textContent+")");
 };
 const submit=id=>$(id).dispatchEvent(new w.Event("submit",{bubbles:true,cancelable:true}));
 w.eval(fs.readFileSync("web/catalog.js","utf8"));
 try {
  await wait(()=>!$("family-editor").hidden,"family setup");
  $("family-names").value="Alex, Jamie";submit("family-editor");
  await wait(()=>!$("household-dashboard").hidden&&$("family-editor").hidden,"dashboard");
  assert.equal($("household-subtitle").textContent,"Alex’s turn to choose.");
  $("key").value="sa_demo_key";submit("connect-form");
  await wait(()=>$("grid").querySelector("button"),"movie grid");
  $("grid").querySelector("button").click();
  await wait(()=>$("details").open&&!$("choose-movie").hidden,"movie dialog");
  $("choose-movie").click();
  await wait(()=>!$("start-movie").hidden&&$("feature-title").textContent==="Heat","featured movie");
  assert.equal($("start-movie").getAttribute("href"),"/watch/movie%3Aheat-1995?restart=1");
  assert.equal($("feature-poster").querySelector("img").getAttribute("src"),origin+"/api/v2/artwork/x?sig=abc");
  $("mark-watched").click();
  await wait(()=>state.history.length===1&&$("feature-title").textContent==="Choose a movie","watched action");
  assert.equal($("household-subtitle").textContent,"Jamie’s turn to choose.");
  assert.equal($("history-list").querySelector("strong").textContent,"Heat");
  $("undo-watched").click();
  await wait(()=>state.history.length===0&&$("feature-title").textContent==="Heat"&&!$("start-movie").hidden,"undo");
  assert.equal(state.picker,"Alex");
  $("disconnect").click();
  await wait(()=>!$("household-dashboard").hidden,"saved state after disconnect");
  assert.equal($("feature-title").textContent,"Heat");
  assert.equal($("start-movie").hidden,true);
  assert.equal($("key").value,"");
  assert.equal(mutations,4);assert.ok(catalogReads>=1);
  profile="child";$("refresh-household").click();
  await wait(()=>$("household-dashboard").hidden,"clear household after profile change");
  assert.equal($("history-list").children.length,0);
  console.log("DOM integration passed: setup, catalog, selection, featured art, playback URL, watched, undo, disconnect persistence and profile change.");
 } finally {dom.window.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
