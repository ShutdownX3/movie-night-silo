const {chromium} = require("playwright");
const assert = require("node:assert/strict");
const fs = require("node:fs");
(async () => {
 const browser = await chromium.launch({executablePath: process.env.CHROMIUM_PATH || "/usr/bin/chromium", headless:true,args:["--no-sandbox"]});
 try {
  const page = await browser.newPage({viewport:{width:1200,height:800}});
  const film = {content_id:"movie:heat-1995",type:"movie",title:"Heat",year:1995,content_rating:"R",runtime:170,overview:"A crime drama",genres:["Crime"]};
  const root = "/api/v2/plugin-content/plugins/42/";
  const origin = "https://silo.test";
  let profile = "p1", account = "7", catalogCalls = 0, lastQuery = "", errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.route(origin+"/**", async route => {
    const req = route.request(), url = new URL(req.url()), path = url.pathname;
    const send = data => route.fulfill({json:data});
    if (path === root+"movie-night") return route.fulfill({contentType:"text/html",body:fs.readFileSync(process.env.MOVIE_NIGHT_TEST_HTML,"utf8")});
    if (path === root+"movie-night.js") return route.fulfill({contentType:"text/javascript",body:fs.readFileSync("web/catalog.js","utf8")});
    if (path === root+"movie-night-context") {
      assert.equal(req.headers().authorization, undefined); return send({account_id:"7",profile_id:profile});
    }
    if (path === root+"movie-night-state") {
      assert.equal(req.headers().authorization, undefined);
      return send({schema:1, family:["Alex","Jamie"],picker:"Alex",selected:null,history:[],can_undo:false,revision:1,csrf:"mock"});
    }
    assert.equal(req.headers().authorization,"Bearer sa_example_test");
    assert.equal(req.headers()["x-profile-id"],"p1");
    assert.equal(req.method(),"GET");
    if (path === "/api/v2/account/me") return send({id:account});
    if (path === "/api/v2/catalog") {
      catalogCalls++; lastQuery = url.searchParams.get("q");
      assert.equal(url.searchParams.get("type"),"movie");
      if (url.searchParams.get("cursor")) return send({items:[{...film,content_id:"movie:alien",title:"Alien"}],total:2,page:{has_more:false}});
      return send({items:[film],total:2,page:{has_more:true,next_cursor:"next-token"}});
    }
    if (path === "/api/v2/catalog/items/movie:heat-1995") return send({...film,overview:"Verified movie synopsis"});
    return route.fulfill({status:404});
  });
  await page.goto(origin+root+"movie-night");
  await page.getByLabel("Silo read-only API key").fill("sa_example_test");
  await page.getByRole("button",{name:"Connect",exact:true}).click();
  await page.getByRole("button",{name:/Heat/}).waitFor();
  await page.getByRole("button",{name:/Heat/}).click();
  await page.getByText("Verified movie synopsis").waitFor();
  await page.getByRole("button",{name:"Close movie details"}).click();
  await page.getByRole("button",{name:"Next",exact:true}).click();
  await page.getByRole("button",{name:/Alien/}).waitFor();
  await page.getByRole("button",{name:"Previous",exact:true}).click();
  await page.getByRole("button",{name:/Heat/}).waitFor();
  await page.getByRole("searchbox").fill("Heat");
  await page.getByRole("button",{name:"Search",exact:true}).click();
  await page.getByRole("button",{name:/Heat/}).waitFor();
  assert.equal(lastQuery,"Heat"); assert.ok(catalogCalls>=4);
  await page.screenshot({path:"/tmp/movie-night-browser.png"});
  // Changed Silo profile must clear visible results before another request.
  profile = "p2";
  await page.getByRole("button",{name:"Search",exact:true}).click();
  await page.getByText("The active Silo account or profile changed.",{exact:false}).waitFor();
  assert.equal(await page.locator("#grid").count(),1);
  assert.equal(await page.locator("#grid button").count(),0);
  profile = "p1"; account = "8";
  await page.getByLabel("Silo read-only API key").fill("sa_example_test");
  await page.getByRole("button",{name:"Connect",exact:true}).click();
  await page.getByText("This API key belongs to a different Silo account.").waitFor();
  assert.deepEqual(errors,[]);
  console.log("Mocked browser integration passed: catalog, details, pagination, search, account mismatch and profile switch.");
 } finally {await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
