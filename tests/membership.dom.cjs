// Shared family UI with two independent signed-in profile contexts.
// Server mutation/authorization and CAS are tested in membership_test.go.
const {JSDOM}=require("jsdom"),assert=require("node:assert/strict"),fs=require("node:fs");
const {setTimeout:delay}=require("node:timers/promises");
(async()=>{
 const html=fs.readFileSync(process.env.MOVIE_NIGHT_TEST_HTML,"utf8");
 const origin="https://silo.example",root="/api/v2/plugin-content/plugins/42/";
 const film={type:"movie",content_id:"movie-tmdb-949",title:"Heat",year:1995,poster_url:"/api/v2/artwork/fixture"};
 const code="MN1.demo-invitation";
 let linked=false,pending=false,rev=1,picker="Jamie",selected=null;
 const family=["Jamie","Alex"];
 const state=(who)=>{
  const member=who==="guest"&&linked,owner=who==="owner",visible=owner||member;
  return {schema:1,family:visible?family:[],picker:visible?picker:"",selected:visible?selected:null,history:[],can_undo:false,revision:visible?rev:0,csrf:who,access:{role:owner?"owner":member?"member":"visitor",slot:member?"Jamie":"",can_pick:owner||(member&&picker==="Jamie"),members:owner?family.map(slot=>({slot,status:slot==="Jamie"?(linked?"linked":pending?"invited":"local"):"local",label:slot==="Jamie"&&linked?"Remote / Jamie":""})):[]}};
 };
 function make(who){
  const uid=who==="owner"?"7":"8",pid=who==="owner"?"p1":"p2";
  const markup=who==="owner"?html:html.replace('data-account-id="7"','data-account-id="8"').replace('data-profile-id="p1"','data-profile-id="p2"').replace('data-primary="true"','data-primary="false"');
  const dom=new JSDOM(markup,{url:origin+root+"movie-night",runScripts:"outside-only"}),w=dom.window,$=id=>w.document.getElementById(id);
  w.TextEncoder=TextEncoder;w.AbortSignal=AbortSignal;w.confirm=()=>true;w.setInterval=()=>0;w.HTMLElement.prototype.scrollIntoView=()=>{};
  w.HTMLDialogElement.prototype.showModal=function(){this.open=true;};
  w.HTMLDialogElement.prototype.close=function(){this.open=false;this.dispatchEvent(new w.Event("close"));};
  w.fetch=async(input,options={})=>{
   const u=new URL(input,origin),path=u.pathname;
   const response=(val,status=200)=>({ok:status<400,status,json:async()=>structuredClone(val)});
   if(path===root+"movie-night-context")return response({account_id:uid,profile_id:pid});
   if(path===root+"movie-night-state")return response(state(who));
   if(path===root+"movie-night-connection")return response({configured:true,revision:1,csrf:"c"});
   if(path===root+"movie-night-catalog")return response(u.searchParams.get("id")?film:{items:[film],total:1,page:{has_more:false}});
   if(path==="/api/v2/theme/branding")return response({accent_color:"#39ff14"});
   if(path===root+"movie-night-action"){
    const a=JSON.parse(options.body);assert.equal(a.csrf,who);assert.equal(a.revision,state(who).revision);
    if(a.action==="invite"){assert.equal(who,"owner");assert.equal(a.slot,"Jamie");pending=true;rev++;return response({...state(who),invite_code:code});}
    if(a.action==="join"){assert.equal(who,"guest");assert.equal(a.invite_code,code);assert.ok(pending);pending=false;linked=true;}
    else if(a.action==="select"){assert.ok(state(who).access.can_pick);selected=a.movie;}
    else if(a.action==="watched"){assert.equal(who,"owner");selected=null;picker="Alex";}
    else if(a.action==="unlink"){assert.equal(who,"owner");linked=false;}
    else throw Error("unexpected mutation "+a.action);
    rev++;return response(state(who));
   }
   throw Error("unexpected "+path);
  };
  w.eval(fs.readFileSync("web/catalog.js","utf8"));
  return {dom,w,$,submit:id=>$(id).dispatchEvent(new w.Event("submit",{bubbles:true,cancelable:true}))};
 }
 const owner=make("owner"),guest=make("guest");
 const wait=async(fn,label)=>{for(let i=0;i<160;i++){if(fn())return;await delay(15);}throw Error(label+" "+owner.$("household-status").textContent+" / "+guest.$("household-status").textContent);};
 try{
  await wait(()=>!owner.$("household-dashboard").hidden&&!guest.$("open-rotation").disabled&&guest.$("grid").querySelector(".select-card"),"initial render");
  assert.equal(owner.$("household-title").textContent,"Jamie’s Pick");
  assert.equal(guest.$("household-dashboard").hidden,true);assert.equal(guest.$("grid").querySelector(".select-card").hidden,true);
  assert.equal(guest.$("open-rotation").textContent,"Join family");
  owner.$("open-rotation").click();
  owner.$("membership-list").querySelector("button").click();
  await wait(()=>!owner.$("invitation-box").hidden&&owner.$("invitation-code").value===code,"owner invite code");
  owner.$("close-rotation").click();assert.equal(owner.$("invitation-code").value,"");
  guest.$("open-rotation").click();
  assert.equal(guest.$("join-form").hidden,false);
  guest.$("join-code").value=code;guest.submit("join-form");
  await wait(()=>!guest.$("household-dashboard").hidden&&!guest.$("rotation-dialog").open,"guest joins");
  assert.match(guest.$("membership-notice").textContent,/Linked as Jamie/);
  assert.equal(guest.$("open-scene").hidden,true);assert.equal(guest.$("grid").querySelector(".select-card").hidden,false);
  guest.$("grid").querySelector(".select-card").click();
  await wait(()=>!guest.$("start-movie").hidden&&guest.$("feature-title").textContent==="Heat","remote selection");
  assert.equal(guest.$("mark-watched").hidden,true); assert.equal(guest.$("clear-feature").hidden,false);
  owner.$("refresh-household").click();await wait(()=>owner.$("feature-title").textContent==="Heat","owner sees remote pick");
  owner.$("mark-watched").click();await wait(()=>owner.$("household-title").textContent==="Alex’s Pick","rotate");
  guest.$("refresh-household").click();await wait(()=>guest.$("household-title").textContent==="Alex’s Pick","guest sees next turn");
  assert.equal(guest.$("grid").querySelector(".select-card").hidden,true);
  guest.$("open-rotation").click();assert.equal(guest.$("picker-form").hidden,true);assert.equal(guest.$("edit-family").hidden,true);
  assert.equal(guest.$("leave-family").hidden,false);guest.$("close-rotation").click();
  owner.$("open-rotation").click();owner.$("membership-list").querySelector("button").click();
  await wait(()=>!linked,"unlink");owner.$("close-rotation").click();
  guest.$("refresh-household").click();await wait(()=>guest.$("household-dashboard").hidden&&guest.$("open-rotation").textContent==="Join family","revocation");
  assert.equal(guest.$("cinema-backdrop").hidden,true);assert.equal(guest.$("grid").querySelector(".select-card").hidden,true);
  console.log("Shared family DOM: invite, linked non-primary profile, remote pick, owner history action, next picker, hidden unauthorized controls and revocation.");
 }finally{owner.dom.window.close();guest.dom.window.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
