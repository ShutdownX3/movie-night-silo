const {test} = require("node:test");
const assert = require("node:assert/strict");
const {catalogParams, imageTarget, detailPath, movieRows, matchesContext, metadata} = require("../web/catalog.js");
test("catalog filters to movies and carries opaque cursor", () => {
  const p = catalogParams("  heat & snow  ", "-year", "abc+/=");
  assert.equal(p.get("type"), "movie");
  assert.equal(p.get("q"), "heat & snow");
  assert.equal(p.get("sort"), "-year");
  assert.equal(p.get("cursor"), "abc+/=");
  assert.equal(p.get("limit"), "48");
  assert.equal(catalogParams("", "bad", "").get("sort"), "title");
});
test("image URLs use only the signed native same-origin artwork route", () => {
  const origin = "https://silo.example";
  assert.equal(imageTarget("/api/v2/artwork/movie/abc?sig=x",origin), origin+"/api/v2/artwork/movie/abc?sig=x");
  for (const image of ["https://elsewhere.example/api/v2/artwork/a", "//elsewhere.example/a", "javascript:alert(1)", "/api/v2/catalog", "https://a:b@silo.example/api/v2/artwork/a"]) assert.equal(imageTarget(image,origin), "");
});
test("detail paths use canonical movie ids only", () => {
  for (const id of ["movie-tmdb-949","movie-imdb-tt0113277","movie-tvdb-123","local-0123456789abcdef0123456789ab","movie:heat-1995"]) {
    assert.equal(detailPath(id), "/api/v2/catalog/items/"+id);
  }
  for (const id of ["series:abc","movie:../a","movie:%2f","movie:foo?x=1","movie:foo#bar","movie-tmdb-123/evil","movie-tmdb-123\n","movie-tmdb-abc","movie-imdb-123","series-tvdb-123","local-123","local-0123456789abcdef0123456789ag","movie:"+"a".repeat(181),null]) assert.equal(detailPath(id),"");
});
test("viewer context must match BOTH account and profile", () => {
  assert.equal(matchesContext({account_id:"7",profile_id:"p1"},"7","p1"),true);
  assert.equal(matchesContext({account_id:"8",profile_id:"p1"},"7","p1"),false);
  assert.equal(matchesContext({account_id:"7",profile_id:"p2"},"7","p1"),false);
  assert.equal(matchesContext({account_id:"7",profile_id:""},"7",""),false);
});
test("catalog strips nonmovie or malformed entries", () => {
  const m = {type:"movie",title:"Heat",content_id:"movie:heat"};
  assert.deepEqual(movieRows({items:[m,null,{type:"series",title:"S",content_id:"series:s"},{type:"movie"}]}),[m]);
  assert.throws(()=>movieRows({wrong:[]}));
  assert.equal(metadata({year:1995,runtime:170,content_rating:"R"}),"1995 · R · 170 min");
});
test("native playback path starts from beginning; invalid movie IDs rejected", () => {
 const {playbackPath,movieReference}=require("../web/catalog.js");
 assert.equal(playbackPath("movie-tmdb-949"),"/watch/movie-tmdb-949?restart=1");
 assert.deepEqual(movieReference({content_id:"movie-tmdb-949",title:"Heat",year:1995}),{id:"movie-tmdb-949",title:"Heat",year:1995});
 assert.equal(playbackPath("movie:heat-1995"),"/watch/movie%3Aheat-1995?restart=1");
 assert.equal(playbackPath("movie:../a"),"");
 assert.deepEqual(movieReference({content_id:"movie:heat",title:" Heat ",year:1995}),{id:"movie:heat",title:"Heat",year:1995});
 assert.equal(movieReference({content_id:"series:x",title:"A"}),null);
});
