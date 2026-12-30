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
    // Preserve the native colon delimiter; reject path separators and noncanonical segments.
    if (typeof id !== "string" || !/^movie:[A-Za-z0-9._~:-]+$/.test(id)) return "";
    return "/api/v2/catalog/items/" + id;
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
    module.exports = {catalogParams, imageTarget, detailPath, movieRows, matchesContext, metadata};
    return;
  }
  const $ = id => document.getElementById(id);
  const app = $("app");
  if (!app || !app.dataset.profileId || !$("connect-form")) return;
  const accountID = app.dataset.accountId;
  const profileID = app.dataset.profileId;
  let key = "", generation = 0, requestNumber = 0, detailNumber = 0, connected = false, busy = false;
  let cursors = [""], page = 0, query = "", sort = "title", nextCursor = "";
  const contextURL = new URL("./movie-night-context", location.href);
  const empty = node => node.replaceChildren();
  const setText = (id, value) => { $(id).textContent = value; };
  function reset(message = "") {
    generation++; requestNumber++; detailNumber++;
    key = ""; connected = false; busy = false;
    $("key").value = "";
    $("connect-button").disabled = false;
    $("catalog").hidden = true; $("connect").hidden = false;
    empty($("grid")); empty($("detail-art"));
    if ($("details").open) $("details").close();
    setText("detail-title", ""); setText("details-meta", ""); setText("overview", "");
    setText("connect-status", message);
    $("paging").hidden = true;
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
  async function api(path, currentGeneration) {
    if (!key || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    await checkContext();
    if (!key || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    const result = await json(path, {credentials:"omit", headers:{Accept:"application/json", Authorization:"Bearer " + key, "X-Profile-Id":profileID}});
    await checkContext();
    if (!key || currentGeneration !== generation) throw new AuthorityError("Connect again.");
    return result;
  }
  const message = error => error instanceof AuthorityError ? error.message :
    error instanceof Error && /^Silo (returned|is rate)/.test(error.message) ? error.message : "Could not read the Silo catalog. Check the connection and try again.";
  function fail(error, expectedGeneration, target) {
    if (expectedGeneration !== generation) return;
    if (error instanceof AuthorityError) reset(error.message);
    else setText(target, message(error));
  }
  $("connect-form").addEventListener("submit", async event => {
    event.preventDefault();
    if (busy) return;
    const entered = $("key").value.trim();
    $("key").value = "";
    if (!entered.startsWith("sa_") || entered.length > 1024 || /\s/.test(entered)) {
      setText("connect-status", "Enter a Silo API key beginning with sa_."); return;
    }
    key = entered; const g = ++generation; busy = true;
    $("connect-button").disabled = true; setText("connect-status", "Verifying your account and profile…");
    try {
      const account = await api("/api/v2/account/me", g);
      if (String(account.id) !== accountID) throw new AuthorityError("This API key belongs to a different Silo account.");
      connected = true; $("connect").hidden = true; $("catalog").hidden = false;
      $("query").value = ""; $("sort").value = "title"; query = ""; sort = "title"; cursors = [""]; page = 0;
      await loadPage(0);
    } catch (error) {
      if (g === generation) reset(message(error));
    } finally {
      if (g === generation) { busy = false; $("connect-button").disabled = false; }
    }
  });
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
    b.append(poster, title, info); b.addEventListener("click", () => showDetails(movie));
    return b;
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
      setText("summary", movies.length ? (total !== null ? total.toLocaleString() + " movies" : movies.length + " movies on this page") : "No movies found. Try another search.");
      $("paging").hidden = page === 0 && !nextCursor;
      $("previous").disabled = page === 0; $("next").disabled = !nextCursor;
      setText("page-number", "Page " + (page + 1));
    } catch (error) { if (r === requestNumber) fail(error, g, "summary"); }
  }
  function search() { query = $("query").value; sort = $("sort").value; cursors = [""]; page = 0; loadPage(0); }
  $("search-form").addEventListener("submit", e => { e.preventDefault(); search(); });
  $("sort").addEventListener("change", search);
  $("clear-search").addEventListener("click", () => { $("query").value = ""; search(); });
  $("next").addEventListener("click", () => { if (nextCursor) { cursors[page + 1] = nextCursor; loadPage(page + 1); } });
  $("previous").addEventListener("click", () => { if (page > 0) loadPage(page - 1); });
  $("disconnect").addEventListener("click", () => reset("Disconnected. Your API key has been cleared."));
  $("close-details").addEventListener("click", () => $("details").close());
  $("details").addEventListener("close", () => { detailNumber++; empty($("detail-art")); $("detail-art").hidden = true; });
  function detail(movie) {
    setText("detail-title", movie.title);
    setText("details-meta", [metadata(movie), Array.isArray(movie.genres) ? movie.genres.filter(g => typeof g === "string").join(", ") : ""].filter(Boolean).join(" · "));
    setText("overview", movie.overview || "No synopsis available.");
    const artwork = $("detail-art"); empty(artwork);
    artwork.hidden = !addImage(artwork, movie.backdrop_url, "", true);
  }
  async function showDetails(movie) {
    const g = generation, r = ++detailNumber;
    // Do not reveal cached detail metadata until the launch context is checked.
    try {
      await checkContext();
      if (g !== generation || r !== detailNumber) return;
      detail(movie); if (!$("details").open) $("details").showModal();
      const path = detailPath(movie.content_id);
      if (!path) return;
      setText("overview", "Loading movie details…");
      const result = await api(path, g);
      if (g !== generation || r !== detailNumber || !$("details").open) return;
      if (result.type !== "movie" || result.content_id !== movie.content_id) throw new Error("Unexpected detail response");
      detail(result);
    } catch (error) {
      if (r !== detailNumber || g !== generation) return;
      if (error instanceof AuthorityError) reset(error.message);
      else { if ($("details").open) setText("overview", message(error)); else setText("summary", message(error)); }
    }
  }
  // Identity checks renew the short-lived launch cookie via Silo, not via the API key.
  async function revalidate() {
    if (!connected) return;
    const g = generation;
    try { await checkContext(); } catch (error) { if (g === generation) reset(message(error)); }
  }
  setInterval(revalidate, 45000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) revalidate(); });
  window.addEventListener("pagehide", () => reset());
})();
