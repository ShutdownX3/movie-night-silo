"use strict";
(() => {
  const pageSize = 48;
  const allowedSort = new Set(["title", "-added_at", "-year", "-rating"]);
  function catalogParams(query, sort, cursor) {
    const params = new URLSearchParams({type: "movie", limit: String(pageSize), sort: allowedSort.has(sort) ? sort : "title"});
    if (query.trim()) params.set("q", query.trim().slice(0, 120));
    if (cursor) params.set("cursor", cursor);
    return params;
  }
  function imageTarget(value, origin) {
    if (typeof value !== "string" || !value) return "";
    try {
      const u = new URL(value, origin);
      if (u.origin !== origin || u.username || u.password || !u.pathname.startsWith("/api/v2/artwork/")) return "";
      return u.href;
    } catch { return ""; }
  }
  function detailPath(id) {
    // Native Silo uses provider-based IDs and an opaque local fallback.
    // Preserve the exact ID; allow only known URL-safe formats.
    if (typeof id !== "string" || id.length > 180 || id.trim() !== id || !/^(?:movie-(?:tmdb|tvdb)-[0-9]+|movie-imdb-tt[0-9]+|local-[0-9a-f]{28}|movie:[A-Za-z0-9._~:-]+)$/.test(id)) return "";
    return "/api/v2/catalog/items/" + id;
  }
  function playbackPath(id) {
    return detailPath(id) ? "/watch/" + encodeURIComponent(id) + "?restart=1" : "";
  }
  function movieReference(movie) {
    if (!detailPath(movie?.content_id) || typeof movie.title !== "string" || !movie.title.trim()) return null;
    const id = movie.content_id;
    if (id.length > 180) return null;
    const title = movie.title.trim();
    if (new TextEncoder().encode(title).length > 300) return null;
    return {id, title, year:Number.isInteger(movie.year) && movie.year >= 0 && movie.year <= 3000 ? movie.year : 0};
  }
  function movieRows(payload) {
    if (!payload || !Array.isArray(payload.items)) throw new Error("Unexpected Silo catalog response.");
    return payload.items.filter(m => m && m.type === "movie" && typeof m.title === "string" && typeof m.content_id === "string");
  }
  function matchesContext(context, accountID, profileID) {
    return Boolean(profileID && context && String(context.account_id) === accountID && context.profile_id === profileID);
  }
  function metadata(movie) {
    return [Number.isInteger(movie.year) && movie.year > 0 ? movie.year : "",
      typeof movie.content_rating === "string" ? movie.content_rating : "",
      Number.isInteger(movie.runtime) && movie.runtime > 0 ? movie.runtime + " min" : ""
    ].filter(Boolean).join(" · ");
  }
  if (typeof module !== "undefined" && module.exports) {
    module.exports = {catalogParams, imageTarget, detailPath, movieRows, matchesContext, metadata, playbackPath, movieReference};
    return;
  }
  const $ = id => document.getElementById(id);
  const app = $("app");
  if (!app || !app.dataset.profileId || !$("connect-form")) return;
  const accountID = app.dataset.accountId;
  const profileID = app.dataset.profileId;
  let connection = null, generation = 0, requestNumber = 0, detailNumber = 0, connected = false, busy = false;
  let cursors = [""], page = 0, query = "", sort = "title", nextCursor = "", searchTimer = null;
  const searchDelay = 300;
  const primary = app.dataset.primary === "true";
  const hasDashboard = Boolean($("household"));
  const role = () => household?.access?.role || (primary?"owner":"visitor");
  const canPick = () => !!household && (household.access ? household.access.can_pick : primary);
  const isOwner = () => role()==="owner";
  const connectionURL = new URL("./movie-night-connection", location.href);
  const connectionActionURL = new URL("./movie-night-connection-action", location.href);
  const catalogURL = new URL("./movie-night-catalog", location.href);
  const stateURL = new URL("./movie-night-state", location.href);
  const actionURL = new URL("./movie-night-action", location.href);
  let household = null, stateSequence = 0, saving = false, editRevision = null, detailsRevision = null, detailChoice = null, featureSequence = 0, verifiedFeature = "";
  const contextURL = new URL("./movie-night-context", location.href);
  const defaultLook={frame:"deco",background:"deco",dim:55,light:70,sign:"auto",sign_text:""};
  const builtinScenes=[
    ["Art Deco",{...defaultLook}],
    ["Multiplex",{...defaultLook,frame:"multiplex",background:"modern",dim:52,light:65}],
    ["Classic marquee",{...defaultLook,frame:"classic",background:"palace",dim:48,light:85}],
    ["Minimalist",{...defaultLook,frame:"minimal",background:"modern",dim:68,light:30,sign:"off"}],
    ["Neon",{...defaultLook,frame:"neon",background:"modern",dim:64,light:90}],
    ["Private screening room",{...defaultLook,frame:"walnut",background:"deco",dim:63,light:45}]
  ];
  let sceneDraft=null,sceneEditRevision=null;
  const copyScene = scene=>scene?{look:{...scene.look},presets:scene.presets.map(p=>({name:p.name,look:{...p.look}}))}:{look:{...defaultLook},presets:[]};
  const empty = node => node.replaceChildren();
  const setText = (id, value) => { $(id).textContent = value; if(id === "household-status" && hasDashboard) $("rotation-status").textContent = value; };
  function cancelSearch() { if(searchTimer !== null) { clearTimeout(searchTimer); searchTimer = null; } }
  function reset(message = "") {
    cancelSearch(); generation++; requestNumber++; detailNumber++;
    connection = null; connected = false; busy = false;
    $("key").value = "";
    $("connect-button").disabled = false;
    $("catalog").hidden = true; $("connect").hidden = false;
    empty($("grid")); empty($("detail-art"));
    if ($("details").open) $("details").close();
    setText("detail-title", ""); setText("details-meta", ""); setText("overview", "");
    setText("connect-status", message);
    $("paging").hidden = true;
    if (hasDashboard) {
      featureSequence++; verifiedFeature = "";
      $("start-movie").hidden = true; empty($("feature-poster")); $("feature-poster").hidden = true;
      clearHousehold();
    }
  }
  class AuthorityError extends Error {}
  async function json(url, init) {
    const response = await fetch(url, {...init, cache: "no-store", redirect: "error", signal: AbortSignal.timeout(15000)});
    if (!response.ok) {
      if (response.status === 401 || response.status === 403) throw new AuthorityError("Access was refused. Verify your key and profile, or reopen Movie Night in Silo.");
      if (response.status === 429) throw new Error("Silo is rate limiting requests. Please try again shortly.");
      throw new Error("Silo returned HTTP " + response.status + ". Please try again.");
    }
    return response.json();
  }
  async function checkContext() {
    let context;
    try { context = await json(contextURL.href, {credentials: "same-origin", headers: {Accept: "application/json"}}); }
    catch { throw new AuthorityError("Your Silo plugin session could not be verified. Return to Silo and reopen Movie Night."); }
    if (!matchesContext(context, accountID, profileID)) throw new AuthorityError("The active Silo account or profile changed. Return to Silo and reopen Movie Night.");
  }
  class CatalogError extends Error { constructor(message,status){super(message);this.status=status;} }
  async function pluginJSON(url, init = {}) {
    const response=await fetch(url,{...init,credentials:"same-origin",cache:"no-store",redirect:"error",signal:AbortSignal.timeout(25000)});
    let data; try {data=await response.json();} catch {throw new CatalogError("Movie Night could not read the response.",response.status);}
    if(!response.ok)throw new CatalogError(typeof data.error==="string"?data.error:"Movie Night returned HTTP "+response.status+".",response.status);
    return data;
  }
  async function api(path, currentGeneration) {
    if (!connected || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    await checkContext();
    if (!connected || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    const target=new URL(catalogURL.href);
    if(path.startsWith("/api/v2/catalog?")) target.search=path.slice(path.indexOf("?"));
    else if(path.startsWith("/api/v2/catalog/items/")) target.searchParams.set("id",path.slice("/api/v2/catalog/items/".length));
    else throw new CatalogError("Unsupported catalog operation.",400);
    const result=await pluginJSON(target.href,{headers:{Accept:"application/json"}});
    await checkContext();
    if (!connected || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    return result;
  }
  const message=error=>error instanceof AuthorityError||error instanceof CatalogError?error.message:"Could not read the Silo catalog. Check the connection and try again.";
  function showConnectionError(error) {
    cancelSearch(); connected=false; requestNumber++; detailNumber++; featureSequence++; verifiedFeature="";
    $("catalog").hidden=true; $("connect").hidden=false; empty($("grid")); empty($("detail-art"));
    if($("details").open)$("details").close();
    if(hasDashboard){$("start-movie").hidden=true;empty($("feature-poster"));$("feature-poster").textContent=household?.selected?.title||"Movie Night";}
    $("forget-connection").hidden=!connection?.configured;
    setText("connect-status",message(error));
  }
  function fail(error, expectedGeneration, target) {
    if (expectedGeneration !== generation) return;
    if (error instanceof AuthorityError) reset(error.message);
    else if(error instanceof CatalogError && error.status===403)showConnectionError(error);
    else setText(target,message(error));
  }
  async function readConnection(){
    await checkContext();
    const status=await pluginJSON(connectionURL.href,{headers:{Accept:"application/json"}});
    await checkContext();
    if(typeof status.configured!=="boolean"||!Number.isSafeInteger(status.revision)||typeof status.csrf!=="string")throw new CatalogError("Invalid saved connection response.",502);
    return status;
  }
  async function openCatalog(){
    cancelSearch(); connected=true; $("connect").hidden=true; $("catalog").hidden=false;
    $("query").value=""; $("sort").value="title"; query="";sort="title";cursors=[""];page=0;
    const initialRequest = requestNumber;
    if(hasDashboard)await refreshHousehold();
    if(connected && requestNumber === initialRequest)await loadPage(0);
    if(hasDashboard)updateCinemaBackdrop();
  }
  async function initializeConnection(){
    if(busy)return;busy=true;$("connect-button").disabled=true;
    const g=++generation;setText("connect-status","Checking saved connection…");
    try{
      const status=await readConnection();if(g!==generation)return;
      connection=status;$("forget-connection").hidden=!status.configured;
      if(status.configured)await openCatalog();else setText("connect-status","");
    }catch(error){if(g===generation){if(error instanceof AuthorityError)reset(error.message);else showConnectionError(error);}}
    finally{if(g===generation){busy=false;$("connect-button").disabled=false;}}
  }
  $("connect-form").addEventListener("submit",async event=>{
    event.preventDefault();if(busy)return;
    const entered=$("key").value.trim();$("key").value="";
    if(!entered.startsWith("sa_")||entered.length>1024||/\s/.test(entered)){setText("connect-status","Enter a Silo API key beginning with sa_.");return;}
    const g=++generation;busy=true;$("connect-button").disabled=true;setText("connect-status","Verifying and saving your connection…");
    try{
      const status=await readConnection();if(g!==generation)return;
      const next=await pluginJSON(connectionActionURL.href,{method:"POST",headers:{Accept:"application/json","Content-Type":"application/json"},body:JSON.stringify({action:"save",key:entered,revision:status.revision,csrf:status.csrf})});
      await checkContext();if(g!==generation)return;
      connection=next;await openCatalog();
    }catch(error){if(g===generation){if(error instanceof AuthorityError)reset(error.message);else showConnectionError(error);}}
    finally{if(g===generation){busy=false;$("connect-button").disabled=false;}}
  });
  async function forgetConnection(){
    if(busy||!confirm("Forget the saved Silo key for this profile?"))return;
    cancelSearch(); const g=++generation;busy=true;
    try{
      const status=await readConnection();if(g!==generation)return;
      await pluginJSON(connectionActionURL.href,{method:"POST",headers:{Accept:"application/json","Content-Type":"application/json"},body:JSON.stringify({action:"forget",revision:status.revision,csrf:status.csrf})});
      await checkContext();if(g!==generation)return;
      reset("Saved connection removed. Enter a key to reconnect."); if(hasDashboard)refreshHousehold();
    }catch(error){if(g===generation){showConnectionError(error);}}
    finally{busy=false;}
  }
  $("forget-connection").addEventListener("click",forgetConnection);
  function applyBrandAccent(raw) {
    if(typeof raw!=="string"||!/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(raw))return;
    let hex=raw.toLowerCase();if(hex.length===4)hex="#"+[...hex.slice(1)].map(c=>c+c).join("");
    const rgb=value=>[1,3,5].map(i=>parseInt(value.slice(i,i+2),16));
    const lum=value=>rgb(value).map(c=>{c/=255;return c<=.04045?c/12.92:((c+.055)/1.055)**2.4;}).reduce((sum,c,i)=>sum+c*[.2126,.7152,.0722][i],0);
    const ratio=(a,b)=>(Math.max(lum(a),lum(b))+.05)/(Math.min(lum(a),lum(b))+.05);
    const dark="#141417",light="#ffffff",label=ratio(hex,dark)>=4.5?dark:ratio(hex,light)>=4.5?light:"#000000";
    const surface=document.documentElement.dataset.theme==="light"?"#ffffff":"#28282e";
    let text=hex;const target=surface==="#ffffff"?[0,0,0]:[255,255,255];
    for(let i=0;i<=20&&ratio(text,surface)<4.5;i++)text="#"+rgb(hex).map((v,j)=>Math.round(v+(target[j]-v)*i/20).toString(16).padStart(2,"0")).join("");
    const style=document.documentElement.style;style.setProperty("--accent",hex);style.setProperty("--accent-text",text);style.setProperty("--on-accent",label);
  }
  fetch("/api/v2/theme/branding",{credentials:"omit",cache:"no-store",redirect:"error"}).then(r=>r.ok?r.json():null).then(d=>applyBrandAccent(d?.accent_color)).catch(()=>{});
  function addImage(container, raw, title, eager = false) {
    const url = imageTarget(raw, location.origin);
    if (!url) return false;
    const img = document.createElement("img");
    img.alt = title; img.loading = eager ? "eager" : "lazy"; img.decoding = "async"; img.referrerPolicy = "no-referrer";
    img.addEventListener("error", () => { img.remove(); if (container.id === "detail-art") container.hidden = true; });
    img.src = url; container.append(img);
    return true;
  }
  function card(movie) {
    const b = document.createElement("button"); b.type = "button"; b.className = "movie";
    const poster = document.createElement("div"); poster.className = "poster"; poster.textContent = movie.title;
    addImage(poster, movie.poster_url, "");
    const title = document.createElement("strong"); title.textContent = movie.title;
    const info = document.createElement("small"); info.textContent = metadata(movie);
    b.append(poster); b.setAttribute("aria-label", movie.title);
    const entry=document.createElement("div"); entry.className="movie-entry";
    const wrap=document.createElement("div");wrap.className="poster-wrap";wrap.append(b);entry.append(wrap,title,info);
    entry.addEventListener("click",()=>showDetails(movie));
    if(hasDashboard){
      const choose=document.createElement("button");choose.type="button";choose.className="primary select-card";choose.textContent="Select movie";choose.hidden=!canPick();
      choose.setAttribute("aria-label","Select "+movie.title+" for Movie Night");
      choose.addEventListener("click",event=>{event.stopPropagation();chooseFromCatalog(movie);});wrap.append(choose);
    }
    return entry;
  }
  async function chooseFromCatalog(movie, revision=household?.revision) {
    if(!canPick()){setText("summary","Only the current picker can choose a movie.");return;}
    if(!household?.family.length){setText("summary","Set up your household before choosing a movie.");$("household").scrollIntoView({behavior:"smooth"});return;}
    const ref=movieReference(movie);
    if(!ref){setText("summary","Silo returned an unsupported movie identifier or title. No selection was saved.");return;}
    if(household.selected && household.selected.id!==ref.id && !confirm("Replace the current featured movie?"))return;
    if(await mutate("select",{movie:ref},revision)){if($("details").open)$("details").close();$("household").scrollIntoView({behavior:"smooth"});}
  }
  async function loadPage(targetPage) {
    if (!connected) return;
    const g = generation, r = ++requestNumber;
    detailNumber++; if ($("details").open) $("details").close();
    empty($("grid")); $("paging").hidden = true; setText("summary", "Loading movies…");
    try {
      const payload = await api("/api/v2/catalog?" + catalogParams(query, sort, cursors[targetPage]).toString(), g);
      if (g !== generation || r !== requestNumber) return;
      const movies = movieRows(payload);
      const fragment = document.createDocumentFragment();
      for (const movie of movies) fragment.append(card(movie));
      $("grid").append(fragment);
      page = targetPage;
      nextCursor = payload.page?.has_more && typeof payload.page.next_cursor === "string" && payload.page.next_cursor !== cursors[page] ? payload.page.next_cursor : "";
      cursors.length = page + 1;
      const total = Number.isSafeInteger(payload.total) && payload.total_exact !== false ? payload.total : null;
      setText("summary", movies.length ? (total !== null ? total.toLocaleString() + (total===1?" movie":" movies") : movies.length + (movies.length===1?" movie on this page":" movies on this page")) : "No movies found. Try another search.");
      $("paging").hidden = page === 0 && !nextCursor;
      $("previous").disabled = page === 0; $("next").disabled = !nextCursor;
      setText("page-number", "Page " + (page + 1));
    } catch (error) { if (r === requestNumber) fail(error, g, "summary"); }
  }
  function search() { cancelSearch(); if(!connected)return; query = $("query").value; sort = $("sort").value; cursors = [""]; page = 0; nextCursor = ""; loadPage(0); }
  function scheduleSearch() {
    cancelSearch(); if(!connected)return;
    // Invalidate pending responses immediately, before the debounce fires.
    requestNumber++;detailNumber++;nextCursor="";$("paging").hidden=true;
    empty($("grid"));setText("summary","Searching…");
    searchTimer=setTimeout(()=>{searchTimer=null;search();},searchDelay);
  }
  $("query").addEventListener("input",e=>{if(!e.isComposing)scheduleSearch();});
  $("query").addEventListener("compositionend",scheduleSearch);
  $("search-form").addEventListener("submit", e => { e.preventDefault(); search(); });
  $("sort").addEventListener("change", search);
  $("clear-search").addEventListener("click", () => { $("query").value = ""; search(); });
  $("next").addEventListener("click", () => { if (nextCursor) { cursors[page + 1] = nextCursor; loadPage(page + 1); } });
  $("previous").addEventListener("click", () => { if (page > 0) loadPage(page - 1); });
  $("disconnect").addEventListener("click",forgetConnection);
  $("close-details").addEventListener("click", () => $("details").close());
  $("details").addEventListener("close", () => { detailNumber++; detailChoice = null; if(hasDashboard) $("choose-movie").hidden=true; empty($("detail-art")); $("detail-art").hidden = true; });
  function detail(movie) {
    setText("detail-title", movie.title);
    setText("details-meta", [metadata(movie), Array.isArray(movie.genres) ? movie.genres.filter(g => typeof g === "string").join(", ") : ""].filter(Boolean).join(" · "));
    setText("overview", movie.overview || "No synopsis available.");
    const artwork = $("detail-art"); empty(artwork);
    artwork.hidden = !addImage(artwork, movie.backdrop_url, "", true);
  }
  async function showDetails(movie) {
    const g = generation, r = ++detailNumber;
    detailChoice = null; detailsRevision = household?.revision ?? null;
    if(hasDashboard) $("choose-movie").hidden = true;
    $("open-silo-detail").hidden = true;
    // Do not reveal cached detail metadata until the launch context is checked.
    try {
      await checkContext();
      if (g !== generation || r !== detailNumber) return;
      detail(movie); if (!$("details").open) $("details").showModal();
      if(canPick() && household?.family.length && detailsRevision!==null && movieReference(movie)){detailChoice=movieReference(movie);$("choose-movie").hidden=false;}
      const path = detailPath(movie.content_id);
      if (!path) return;
      setText("overview", "Loading movie details…");
      const result = await api(path, g);
      if (g !== generation || r !== detailNumber || !$("details").open) return;
      if (result.type !== "movie" || result.content_id !== movie.content_id) throw new Error("Unexpected detail response");
      detail(result);
      const ref = movieReference(result);
      if (ref) {
        $("open-silo-detail").href = "/item/" + encodeURIComponent(ref.id); $("open-silo-detail").hidden = false;
        if(canPick() && household?.family.length && detailsRevision !== null) {
          detailChoice = ref; $("choose-movie").hidden = false;
        }
      }
    } catch (error) {
      if (r !== detailNumber || g !== generation) return;
      if (error instanceof AuthorityError) reset(error.message);
      else { if ($("details").open) setText("overview", message(error)); else setText("summary", message(error)); }
    }
  }
  function clearHousehold() {
    stateSequence++; household = null; saving = false; editRevision = null;
    $("household-dashboard").hidden = true; $("membership-notice").hidden=true; $("join-form").hidden=true; clearInvitation(); updateCinemaBackdrop(); $("history-panel").hidden = true; $("family-editor").hidden = true;
    if($("rotation-dialog").open)$("rotation-dialog").close();
    $("open-rotation").disabled = true; $("open-scene").disabled=true; $("open-scene").hidden=true;
    closeScene(); $("rotation-view").hidden=true;setText("household-title", "Movie Night");
    empty($("rotation-list")); empty($("history-list")); empty($("membership-list"));
    document.querySelectorAll(".select-card").forEach(el=>el.hidden=true);
    setText("feature-title","Choose a movie"); setText("feature-meta",""); setText("feature-overview","");
  }
  async function stateRequest(url, init) {
    await checkContext();
    const result = await fetch(url, {...init, credentials:"same-origin", cache:"no-store", redirect:"error", signal:AbortSignal.timeout(18000)});
    const payload = await result.json();
    if (!result.ok) { const err=new Error(typeof payload.error==="string" ? payload.error : "Movie Night could not complete the request."); err.status=result.status; throw err; }
    await checkContext();
    if (!Array.isArray(payload.family) || !Array.isArray(payload.history) || !Number.isSafeInteger(payload.revision) || typeof payload.csrf!=="string") throw new Error("Invalid Movie Night state response.");
    return payload;
  }
  function setSaving(value) {
    saving = value;
    for (const id of ["refresh-household","open-rotation","open-scene","scene-save","scene-save-preset","scene-cancel","scene-reset","edit-family","save-family","save-picker","mark-watched","clear-feature","undo-watched","choose-movie","submit-join","leave-family","join-family","join-from-setup"]) {
      const el=$(id); if (el) el.disabled=value;
    }
    if (!value && household) {
      $("open-rotation").disabled = false; $("open-scene").disabled=!household.family.length; $("edit-family").disabled = false;
      $("save-picker").disabled = !isOwner()||!!household.selected;
      $("picker-select").disabled = !!household.selected;
    }
  }
  function renderHousehold(next) {
    if (!next) return;
    const previous = household; household=next;
    renderMembership();
    const initialized = next.family.length > 0;
    $("open-rotation").disabled = saving;
    $("open-scene").disabled = saving || !initialized || !isOwner();
    $("open-scene").hidden=!isOwner();
    $("open-rotation").textContent = initialized ? "Family rotation" : isOwner()?"Set up family":"Join family";
    $("edit-family").disabled = saving;
    $("household-dashboard").hidden = !initialized;
    $("history-panel").hidden = !initialized;
    setText("household-title", initialized ? next.picker + "’s Pick" : "Movie Night");
    if (!initialized) {
      featureSequence++;verifiedFeature="";$("start-movie").hidden=true;empty($("feature-poster"));empty($("history-list"));empty($("rotation-list"));
      setText("feature-title","Choose a movie");setText("feature-meta","");setText("feature-overview","");
      updateCinemaBackdrop();
      if (!previous && isOwner() && $("family-editor").hidden && $("join-form").hidden) openFamily();
      return;
    }
    const list=$("rotation-list"), picker=$("picker-select"); empty(list); empty(picker);
    const offset=next.family.indexOf(next.picker);
    const order=next.family.slice(offset).concat(next.family.slice(0,offset));
    order.forEach((name,i)=>{
      const li=document.createElement("li"), person=document.createElement("span"), badge=document.createElement("span");
      person.textContent=name; badge.textContent=i===0?"Current":i===1?"Up next":""; if(i===0) li.className="current";
      li.append(person,badge); list.append(li);
    });
    next.family.forEach(name=>{const option=document.createElement("option");option.value=name;option.textContent=name;picker.append(option);});
    picker.value=next.picker; picker.disabled=!!next.selected; $("save-picker").disabled=saving||!!next.selected;
    setText("rotation-note",isOwner()?(next.selected?"Clear the selection before changing the picker.":"Mark a movie watched to advance the rotation."):(canPick()?"It’s your turn to choose.":"Waiting for "+next.picker+" to choose."));
    const film=next.selected;
    applyScene(sceneDraft?.look || next.scene?.look || defaultLook);
    $("featured").classList.toggle("unselected",!film);
    $("mark-watched").hidden=!film||!isOwner(); $("clear-feature").hidden=!film||!canPick();
    $("browse-movies").hidden=!canPick(); $("browse-movies").textContent=film?"Change movie":"Browse movies";
    setText("feature-kicker",film?"Tonight’s feature":"Next movie");
    setText("feature-title",film?film.title:"Choose a movie");
    if(!film || film.id!==previous?.selected?.id) {
      featureSequence++; verifiedFeature=""; $("start-movie").hidden=true;
      empty($("feature-poster")); $("feature-poster").hidden=false;
      $("feature-poster").textContent=film?film.title:"Movie Night";
      setText("feature-meta",film?.year ? String(film.year) : "");
      setText("feature-overview",film?(connected?"Loading movie artwork…":"Connect to Silo to load artwork and start playback."):"Browse your library to select the next feature.");
    }
    if(film && connected && verifiedFeature!==film.id) loadFeatured(film);
    // A disconnected profile still gets a framed title, never stale artwork.
    if(!connected){$("feature-poster").hidden=false;if(!$("feature-poster").querySelector("img"))$("feature-poster").textContent=film?film.title:"Movie Night";}
    setText("history-heading","Viewing history ("+next.history.length+")");
    empty($("history-list"));
    if(!next.history.length) { const li=document.createElement("li");li.textContent="No movies marked watched yet."; $("history-list").append(li); }
    for(const record of next.history) {
      const li=document.createElement("li"), title=document.createElement("strong"), meta=document.createElement("span");
      title.textContent=record.movie.title; const date=new Date(record.watched_at);
      meta.textContent=record.picker+" · "+(Number.isNaN(date.getTime())?"":date.toLocaleDateString()); li.append(title,meta); $("history-list").append(li);
    }
    $("undo-watched").hidden=!next.can_undo||!isOwner();
    $("export-history").hidden=!isOwner();
    if(!film)setText("feature-overview",canPick()?"Browse your library to select the next feature.":"Waiting for "+next.picker+" to select the next feature.");
    updateCinemaBackdrop();
  }
  function updateCinemaBackdrop(){
    const backdrop=$("cinema-backdrop"),stage=$("featured");
    if(!backdrop||!stage)return;
    const visible=!$("household-dashboard").hidden;
    backdrop.hidden=!visible;
    document.body.classList.toggle("cinema-active",visible);
    if(!visible)return;
    // Document coordinates (not viewport coordinates) keep the image anchored
    // while scrolling. Extend to the hero, then fade out before the catalog.
    const base=document.body.getBoundingClientRect().top;
    const bottom=Math.max(0,stage.getBoundingClientRect().bottom-base);
    const catalog=$("catalog");
    const catalogTop=catalog.hidden?Infinity:catalog.getBoundingClientRect().top-base;
    const height=Math.ceil(Math.max(bottom+28,Math.min(window.innerHeight,catalogTop)));
    const fadeStart=Math.max(0,Math.min(bottom-84,height-120));
    backdrop.style.setProperty("--cinema-height",height+"px");
    backdrop.style.setProperty("--cinema-fade-start",Math.round(fadeStart)+"px");
  }
  function applyScene(look) {
    const stage=$("featured");
    if(!stage)return;
    stage.dataset.frame=look.frame; stage.dataset.background=look.background;
    stage.style.setProperty("--scene-dim",String(look.dim/100));
    stage.style.setProperty("--scene-light",String(look.light/100));
    const backdrop=$("cinema-backdrop");
    if(backdrop){
      backdrop.dataset.background=look.background;
      backdrop.style.setProperty("--scene-dim",String(look.dim/100));
    }
    updateCinemaBackdrop();
    const sign=$("marquee-sign");sign.hidden=look.sign==="off";
    sign.textContent=look.sign==="custom"?(look.sign_text||"Movie Night"):look.sign==="now"?"Now showing":look.sign==="soon"?"Coming soon":household?.selected?"Now showing":"Coming soon";
  }
  function syncSceneControls(){
    const look=sceneDraft.look;
    $("scene-frame").value=look.frame;$("scene-background").value=look.background;
    $("scene-dim").value=look.dim;$("scene-light").value=look.light;
    $("scene-sign").value=look.sign;$("scene-sign-text").value=look.sign_text;
    $("scene-text-label").hidden=look.sign!=="custom";
    setText("scene-dim-value",look.dim+"%");setText("scene-light-value",look.light+"%");
    applyScene(look);
  }
  function rebuildPresets(selected=""){
    const list=$("scene-preset");empty(list);
    const add=(value,name,parent=list)=>{const option=document.createElement("option");option.value=value;option.textContent=name;parent.append(option);};
    add("","Choose a preset");
    const built=document.createElement("optgroup");built.label="Theater presets";list.append(built);
    builtinScenes.forEach(([name],i)=>add("builtin:"+i,name,built));
    if(sceneDraft.presets.length){const custom=document.createElement("optgroup");custom.label="Your presets";list.append(custom);sceneDraft.presets.forEach((p,i)=>add("saved:"+i,p.name,custom));}
    list.value=selected;$("scene-remove").disabled=!selected.startsWith("saved:");
  }
  function closeScene(){
    sceneDraft=null;sceneEditRevision=null;$("scene-editor").hidden=true;$("open-scene").setAttribute("aria-expanded","false");
    applyScene(household?.scene?.look||defaultLook);
  }
  function openScene(){
    if(!household?.family.length||saving||!isOwner())return;
    if(sceneDraft){closeScene();return;}
    sceneDraft=copyScene(household.scene);sceneEditRevision=household.revision;
    $("scene-editor").hidden=false;$("open-scene").setAttribute("aria-expanded","true");
    $("scene-preset-name").value="";setText("scene-status","");syncSceneControls();rebuildPresets();
  }
  function readLook(){
    return {frame:$("scene-frame").value,background:$("scene-background").value,dim:Number($("scene-dim").value),light:Number($("scene-light").value),sign:$("scene-sign").value,sign_text:$("scene-sign-text").value.trim()};
  }
  async function saveScene(closeAfter,selected=""){
    if(!sceneDraft||saving)return;
    sceneDraft.look=readLook();
    if(sceneDraft.look.sign==="custom"&&!sceneDraft.look.sign_text){setText("scene-status","Enter custom marquee text.");return;}
    if(new TextEncoder().encode(sceneDraft.look.sign_text).length>96){setText("scene-status","Shorten the custom text.");return;}
    const save=copyScene(sceneDraft);
    if(await mutate("scene",{scene:save},sceneEditRevision)){
      if(closeAfter){closeScene();return;}
      sceneDraft=copyScene(household.scene);sceneEditRevision=household.revision;syncSceneControls();rebuildPresets(selected);setText("scene-status","Scene preferences saved.");
    }
  }
  function wireScene(){
    $("open-scene").addEventListener("click",openScene);
    $("scene-cancel").addEventListener("click",closeScene);
    $("scene-editor").addEventListener("submit",e=>{e.preventDefault();saveScene(true);});
    for(const id of ["scene-frame","scene-background","scene-dim","scene-light","scene-sign","scene-sign-text"]){
      $(id).addEventListener("input",()=>{
        if(!sceneDraft||saving)return;
        sceneDraft.look=readLook();$("scene-text-label").hidden=sceneDraft.look.sign!=="custom";
        setText("scene-dim-value",sceneDraft.look.dim+"%");setText("scene-light-value",sceneDraft.look.light+"%");applyScene(sceneDraft.look);
      });
    }
    $("scene-preset").addEventListener("change",()=>{
      if(!sceneDraft||saving)return;
      const value=$("scene-preset").value;
      const [type,index]=value.split(":");
      const look=type==="builtin"?builtinScenes[Number(index)]?.[1]:type==="saved"?sceneDraft.presets[Number(index)]?.look:null;
      if(look){sceneDraft.look={...look};syncSceneControls();}
      $("scene-remove").disabled=type!=="saved";
    });
    $("scene-reset").addEventListener("click",()=>{if(sceneDraft){sceneDraft.look={...defaultLook};syncSceneControls();rebuildPresets();}});
    $("scene-save-preset").addEventListener("click",()=>{
      if(!sceneDraft||saving)return;
      const name=$("scene-preset-name").value.trim();
      if(!name||new TextEncoder().encode(name).length>60){setText("scene-status","Enter a preset name (up to 60 bytes).");return;}
      const look=readLook();
      if(look.sign==="custom"&&!look.sign_text){setText("scene-status","Enter custom marquee text first.");return;}
      let index=sceneDraft.presets.findIndex(p=>p.name.toLowerCase()===name.toLowerCase());
      if(index>=0&&!confirm("Replace this saved preset?"))return;
      if(index<0){if(sceneDraft.presets.length>=12){setText("scene-status","You can save up to 12 presets.");return;}index=sceneDraft.presets.length;}
      sceneDraft.presets[index]={name,look};saveScene(false,"saved:"+index);
    });
    $("scene-remove").addEventListener("click",()=>{
      if(!sceneDraft||saving)return;
      const value=$("scene-preset").value;if(!value.startsWith("saved:"))return;
      const index=Number(value.slice(6));if(!sceneDraft.presets[index]||!confirm("Delete this saved scene preset?"))return;
      sceneDraft.presets.splice(index,1);rebuildPresets();saveScene(false);
    });
  }

  function clearInvitation(){
    $("invitation-code").value="";$("invitation-box").hidden=true;
  }
  function renderMembership(){
    const owner=isOwner(), member=role()==="member", visitor=role()==="visitor";
    $("membership-panel").hidden=!owner||!household.family.length;
    $("edit-family").hidden=!owner;$("picker-form").hidden=!owner;
    $("join-family").hidden=member;$("leave-family").hidden=!member;
    $("membership-notice").hidden=!member&&!visitor;
    if(member)setText("membership-notice","Linked as "+household.access.slot+" · "+(canPick()?"Your turn to choose":"Shared family"));
    else if(visitor)setText("membership-notice","Join an existing Movie Night family with an invitation from the organizer.");
    document.querySelectorAll(".select-card").forEach(el=>el.hidden=!canPick());
    if(!canPick())$("choose-movie").hidden=true;
    const list=$("membership-list");empty(list);
    if(!owner){clearInvitation();return;}
    for(const m of household.access?.members||household.family.map(slot=>({slot,status:"local"}))){
      const li=document.createElement("li"), text=document.createElement("div");
      const name=document.createElement("strong");name.textContent=m.slot;
      const status=document.createElement("div");status.className="muted";status.textContent=m.status==="linked"?"Linked · "+m.label:m.status==="invited"?"Invitation pending":m.status==="expired"?"Invitation expired":"Local participant";
      text.append(name,status);li.append(text);
      if(m.status!=="linked"){
        const invite=document.createElement("button");invite.type="button";invite.textContent=m.status==="local"?"Invite":"New invitation";
        invite.onclick=async()=>{if(saving)return;clearInvitation();if(m.status!=="local"&&!confirm("Invalidate the earlier invitation and create a new one?"))return;await mutate("invite",{slot:m.slot});};li.append(invite);
      }
      if(m.status!=="local"){
        const remove=document.createElement("button");remove.type="button";remove.textContent=m.status==="linked"?"Unlink":"Cancel invite";
        remove.onclick=async()=>{if(saving||!confirm("Remove this account link or invitation? The family member stays in the rotation."))return;clearInvitation();await mutate("unlink",{slot:m.slot});};li.append(remove);
      }
      list.append(li);
    }
  }
  function openJoin(){
    if(!household||saving)return;
    clearInvitation();$("rotation-view").hidden=true;$("family-editor").hidden=true;$("join-form").hidden=false;
    $("join-code").value="";if(!$("rotation-dialog").open)$("rotation-dialog").showModal();$("join-code").focus();
  }
  function wireMembership(){
    $("join-family").addEventListener("click",openJoin);$("join-from-setup").addEventListener("click",openJoin);
    $("cancel-join").addEventListener("click",()=>{if(household?.family.length)openRotation();else if(isOwner())openFamily();else $("rotation-dialog").close();});
    $("join-form").addEventListener("submit",async e=>{
      e.preventDefault();const code=$("join-code").value.trim();if(!code||saving)return;
      $("join-code").value="";if(await mutate("join",{invite_code:code}))$("rotation-dialog").close();
    });
    $("leave-family").addEventListener("click",async()=>{if(!saving&&confirm("Leave this shared family? Your name will remain in its rotation as a local participant.")){if(await mutate("leave"))$("rotation-dialog").close();}});
    $("copy-invitation").addEventListener("click",async()=>{
      const input=$("invitation-code");input.select();
      try{if(!navigator.clipboard)throw Error();await navigator.clipboard.writeText(input.value);setText("household-status","Invitation copied.");}
      catch{setText("household-status","Invitation selected. Copy it and send it privately.");}
    });
  }
  function openRotation() {
    if(!household || saving)return;
    if(!household.family.length){if(isOwner())openFamily();else openJoin();return;}
    $("join-form").hidden=true;
    $("family-editor").hidden=true;editRevision=null;$("rotation-view").hidden=false;
    if(!$("rotation-dialog").open)$("rotation-dialog").showModal();
  }
  function openFamily() {
    if (!household || saving || !isOwner()) return;
    $("join-form").hidden=true;
    editRevision=household.revision; $("rotation-view").hidden=true;$("family-editor").hidden=false; $("family-names").value=household.family.join(", ");
    if(!$("rotation-dialog").open)$("rotation-dialog").showModal();
    $("family-names").focus();
  }
  async function refreshHousehold() {
    if (!hasDashboard || saving) return;
    const seq=++stateSequence;
    try {
      const next=await stateRequest(stateURL.href,{headers:{Accept:"application/json"}});
      if(seq!==stateSequence || saving) return;
      renderHousehold(next);
      setText("household-status","");
    } catch(error) {
      if(seq!==stateSequence) return;
      clearHousehold();
      if(error instanceof AuthorityError) reset(error.message);
      setText("household-status",error instanceof AuthorityError?error.message:"Unable to load saved Movie Night state. "+error.message);
    }
  }
  async function mutate(action, fields={}, expectedRevision=household?.revision) {
    if (!household || saving || expectedRevision==null) return false;
    setSaving(true); stateSequence++;
    const seq=stateSequence, previous=household;
    setText("household-status","Saving…");
    try {
      const response=await stateRequest(actionURL.href,{method:"POST",headers:{Accept:"application/json","Content-Type":"application/json"},body:JSON.stringify({action,revision:expectedRevision,csrf:previous.csrf,...fields})});
      if(seq!==stateSequence) return false;
      const {invite_code: code, ...next}=response;
      setSaving(false); renderHousehold(next);
      if(code){$("invitation-code").value=code;$("invitation-box").hidden=false;$("invitation-code").focus();$("invitation-code").select();}
      setText("household-status", action==="watched"?"Movie recorded. The next family member is up.":action==="undo"?"Last watched action undone.":"Saved.");
      return true;
    } catch(error) {
      if(seq!==stateSequence) return false;
      setSaving(false);
      if(error instanceof AuthorityError) {reset(error.message);return false;}
      // A failed response may have followed a successful write. Never retry automatically.
      clearHousehold(); await refreshHousehold();
      setText("household-status",error.message+" Review the current state before trying again.");
      return false;
    } finally { if(seq===stateSequence) setSaving(false); }
  }
  async function loadFeatured(film) {
    if(!connected || !film || !detailPath(film.id)) return;
    const g=generation, r=++featureSequence;
    $("start-movie").hidden=true; verifiedFeature="";
    try {
      const result=await api(detailPath(film.id),g);
      if(g!==generation || r!==featureSequence || household?.selected?.id!==film.id) return;
      if(result.type!=="movie" || result.content_id!==film.id) throw new Error("Movie unavailable");
      const poster=$("feature-poster"); empty(poster); poster.textContent=result.title; poster.hidden=false; addImage(poster,result.poster_url,"",true);
      setText("feature-meta",metadata(result)); setText("feature-overview",result.overview||"");
      updateCinemaBackdrop();
      const path=playbackPath(result.content_id); if(path){ $("start-movie").href=path; $("start-movie").hidden=false; verifiedFeature=film.id; }
    } catch(error) {
      if(g!==generation || r!==featureSequence) return;
      if(error instanceof AuthorityError) reset(error.message);
      else { setText("feature-overview","This movie could not be loaded from your current Silo library."); }
    }
  }
  if(hasDashboard) {
    wireScene();
    window.addEventListener("resize",updateCinemaBackdrop);
    if(typeof ResizeObserver==="function"){
      const backdropObserver=new ResizeObserver(updateCinemaBackdrop);
      for(const node of [app,$("featured"),$("household-dashboard")])backdropObserver.observe(node);
    }
    $("refresh-household").addEventListener("click",refreshHousehold);
    $("open-rotation").addEventListener("click",openRotation);
    $("close-rotation").addEventListener("click",()=>$("rotation-dialog").close());
    $("rotation-dialog").addEventListener("close",()=>{$("family-editor").hidden=true;$("rotation-view").hidden=true;$("join-form").hidden=true;$("join-code").value="";clearInvitation();editRevision=null;});
    $("edit-family").addEventListener("click",openFamily);
    wireMembership();
    $("cancel-family").addEventListener("click",()=>{if(household?.family.length)openRotation();else $("rotation-dialog").close();});
    $("family-editor").addEventListener("submit",async e=>{
      e.preventDefault();
      const family=$("family-names").value.split(",").map(x=>x.trim()).filter(Boolean);
      if(await mutate("configure",{family},editRevision)){ $("rotation-dialog").close(); $("family-editor").hidden=true;editRevision=null; }
    });
    $("picker-form").addEventListener("submit",e=>{e.preventDefault();mutate("picker",{picker:$("picker-select").value});});
    $("browse-movies").addEventListener("click",()=>{(connected?$("query"):$("key")).focus(); (connected?$("catalog"):$("connect")).scrollIntoView({behavior:"smooth"});});
    $("choose-movie").addEventListener("click",async ()=>{
      if(detailChoice)await chooseFromCatalog({content_id:detailChoice.id,title:detailChoice.title,year:detailChoice.year},detailsRevision);
    });
    $("clear-feature").addEventListener("click",()=>{if(confirm("Clear the featured movie?"))mutate("clear");});
    $("mark-watched").addEventListener("click",()=>{if(confirm("Mark this movie watched and advance the rotation?"))mutate("watched");});
    $("undo-watched").addEventListener("click",()=>mutate("undo"));
    $("export-history").addEventListener("click",()=>{
      if(!household)return; const {csrf, access, invite_code, ...backup}=household;
      const blob=new Blob([JSON.stringify(backup,null,2)],{type:"application/json"}), url=URL.createObjectURL(blob), a=document.createElement("a");
      a.href=url; a.download="movie-night-backup-"+new Date().toISOString().slice(0,10)+".json"; a.click(); setTimeout(()=>URL.revokeObjectURL(url),1000);
    });
    refreshHousehold();
  }
  // Identity checks renew the short-lived launch cookie via Silo, not via the API key.
  async function revalidate() {
    if (!connected && !hasDashboard) return;
    const g = generation;
    try { await checkContext(); if(hasDashboard && g===generation && !saving && !$("rotation-dialog").open && !sceneDraft) refreshHousehold(); } catch (error) { if (g === generation) reset(message(error)); }
  }
  initializeConnection();
  setInterval(()=>{if(!document.hidden)revalidate();}, 15000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) revalidate(); });
  window.addEventListener("pagehide", () => reset());
})();
