const {chromium}=require("playwright");
const fs=require("fs"),assert=require("node:assert/strict");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH||"/usr/bin/chromium",args:["--no-sandbox","--disable-dev-shm-usage","--single-process","--disable-gpu"],headless:true,timeout:15000});
 try {
 const p=await browser.newPage({viewport:{width:2048,height:1080},deviceScaleFactor:1});
 const root="/api/v2/plugin-content/plugins/42/",origin="https://silo.test",film={content_id:"movie-tmdb-949",type:"movie",title:"The Last Screening",year:2026,content_rating:"PG-13",runtime:112,overview:"On the eve of its final show, a neighborhood cinema becomes the setting for an unexpected reunion.",poster_url:"/api/v2/artwork/fixture"};
 let state={schema:1,family:["Jamie","Alex"],picker:"Jamie",selected:{id:film.content_id,title:film.title,year:film.year},history:[],can_undo:false,revision:1,csrf:"test"};
 const errors=[];p.on("pageerror",e=>errors.push(e.message));
 await p.route(origin+"/**",async route=>{
 const u=new URL(route.request().url()),path=u.pathname,send=json=>route.fulfill({json});
 if(path===root+"movie-night")return route.fulfill({contentType:"text/html",body:fs.readFileSync(process.env.MOVIE_NIGHT_TEST_HTML,"utf8")});
 if(path===root+"movie-night.js")return route.fulfill({contentType:"text/javascript",body:fs.readFileSync("web/catalog.js","utf8")});
 const asset=path.match(/movie-night-theater-(deco|modern|palace)\.webp$/);
 if(asset)return route.fulfill({contentType:"image/webp",body:fs.readFileSync("web/theaters/"+asset[1]+".webp")});
 if(path.endsWith("movie-night-icon.webp"))return route.fulfill({contentType:"image/webp",body:fs.readFileSync("web/branding/movie-night.webp")});
 if(path.endsWith("movie-night-font.woff2"))return route.fulfill({contentType:"font/woff2",body:fs.readFileSync("web/fonts/latin.woff2")});
 if(path.endsWith("movie-night-font-ext.woff2"))return route.fulfill({contentType:"font/woff2",body:fs.readFileSync("web/fonts/latin-ext.woff2")});
 if(path==="/api/v2/artwork/fixture")return route.fulfill({contentType:"image/webp",body:fs.readFileSync(process.env.MOVIE_NIGHT_TEST_POSTER||"docs/images/demo-poster.webp")});
 if(path==="/api/v2/theme/branding")return send({accent_color:"#39ff14"});
 if(path===root+"movie-night-context")return send({account_id:"7",profile_id:"p1"});
 if(path===root+"movie-night-state")return send(state);
 if(path===root+"movie-night-connection")return send({configured:true,revision:1,csrf:"test"});
 if(path===root+"movie-night-catalog")return send(u.searchParams.get("id")?film:{items:[film],total:1,page:{has_more:false}});
 if(path===root+"movie-night-action"){const a=route.request().postDataJSON();assert.equal(a.action,"scene");assert.equal(a.revision,state.revision);state={...state,scene:a.scene,revision:state.revision+1};return send(state);}
 return route.fulfill({status:404});
 });
 await p.goto(origin+root+"movie-night");
 await p.locator("#start-movie").waitFor({state:"visible"});
 await p.evaluate(()=>document.fonts.ready);
 await p.waitForTimeout(200);
 const assertBackdrop=async()=>{
  await p.waitForFunction(()=>{
   const b=document.querySelector("#cinema-backdrop").getBoundingClientRect(),f=document.querySelector("#featured").getBoundingClientRect();
   return Math.abs(b.x)<1&&Math.abs(b.y+scrollY)<1&&Math.abs(b.width-document.documentElement.clientWidth)<1&&b.bottom>=f.bottom+20;
  });
  assert.equal(await p.locator("#featured").evaluate(el=>getComputedStyle(el).backgroundColor),"rgba(0, 0, 0, 0)");
  assert.equal(await p.locator("#cinema-backdrop").evaluate(el=>getComputedStyle(el,"::before").filter),"blur(2px)");
 };
 const assertFeatureGap=async()=>{
  const gap=await p.evaluate(()=>document.querySelector(".marquee-frame").getBoundingClientRect().top-document.querySelector(".household-top").getBoundingClientRect().bottom);
  assert.ok(gap>=16&&gap<=36,"Expected tight heading-to-poster spacing; got "+gap);
 };
 await assertBackdrop();await assertFeatureGap();
 assert.equal(await p.locator("#cinema-backdrop").getAttribute("data-background"),"deco");
 const closedHeight=(await p.locator("#cinema-backdrop").boundingBox()).height;
 if(process.env.MOVIE_NIGHT_SCREENSHOTS)await p.screenshot({path:process.env.MOVIE_NIGHT_SCREENSHOTS+"/deco.png"});
 await p.locator("#open-rotation").click();
 assert.equal(await p.locator("#membership-list li").count(),2);
 assert.equal(await p.locator(".mark").getAttribute("src"),"./movie-night-icon.webp");
 assert.ok(await p.locator(".mark").evaluate(el=>el.complete&&el.naturalWidth>0),"embedded icon loaded");
 if(process.env.MOVIE_NIGHT_SCREENSHOTS)await p.screenshot({path:process.env.MOVIE_NIGHT_SCREENSHOTS+"/membership.png"});
 await p.locator("#close-rotation").click();
 await p.locator("#open-scene").click();
 await assertBackdrop();
 assert.ok((await p.locator("#cinema-backdrop").boundingBox()).height>closedHeight);
 for (const frame of ["deco","multiplex","classic","minimal","neon","walnut"]){
  await p.locator("#scene-frame").selectOption(frame);
  assert.equal(await p.locator("#featured").getAttribute("data-frame"),frame);
  assert.ok((await p.locator(".marquee-frame").boundingBox()).width>200);
 }
 await p.locator("#scene-background").selectOption("palace");
 assert.equal(await p.locator("#cinema-backdrop").getAttribute("data-background"),"palace");
 await p.locator("#scene-dim").fill("63");
 assert.equal(await p.locator("#cinema-backdrop").evaluate(el=>el.style.getPropertyValue("--scene-dim")),"0.63");await p.locator("#scene-frame").selectOption("classic");
 await p.locator("#scene-preset-name").fill("Palace");await p.locator("#scene-save-preset").click();
 await p.getByText("Scene preferences saved.").waitFor();assert.equal(state.scene.presets[0].name,"Palace");
 await p.locator("#scene-cancel").click();await assertFeatureGap();if(process.env.MOVIE_NIGHT_SCREENSHOTS)await p.screenshot({path:process.env.MOVIE_NIGHT_SCREENSHOTS+"/classic.png"});
 await p.setViewportSize({width:800,height:900});await assertBackdrop();await assertFeatureGap();
 await p.setViewportSize({width:390,height:844});await assertBackdrop();await assertFeatureGap();if(process.env.MOVIE_NIGHT_SCREENSHOTS)await p.screenshot({path:process.env.MOVIE_NIGHT_SCREENSHOTS+"/mobile.png",fullPage:true});
 assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
 assert.deepEqual(errors,[]); console.log("Real Chromium: compact heading-to-poster gap and full-bleed backdrop at desktop, tablet and phone widths, dynamic backdrop height, live background and dim controls, six frame switches, scene save, no horizontal overflow.");
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exit(1)});
