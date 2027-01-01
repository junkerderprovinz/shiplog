/* Adds a changelog control with a risk dot to the update column of each
 * container in Unraid's Docker tab, fed by the engine through the same-origin
 * proxy. Without the engine the tab stays untouched; DEMO previews the control.
 */
(function () {
  "use strict";

  const PROXY = "/plugins/shiplog/server/status.php";
  const MARK = "data-shiplog";
  const TAG = "[ShipLog]";
  const DEMO = false;

  // Set by shiplog.Docker.page from the plugin cfg. silentUpdate hides Unraid's
  // download log window.
  const PREFS = (window.shiplogPrefs && typeof window.shiplogPrefs === "object") ? window.shiplogPrefs : {};
  const confirmUpdate = PREFS.confirmUpdate !== false;
  const silentUpdate = PREFS.silentUpdate === true;
  // How long Update all keeps asking after its first press, as GlimStone's
  // ConfirmButton does.
  const ARMED_MS = 4000;
  // autoUpdate.enabled is the scheduled auto-update switch; exclude lists the
  // containers left out of it (AUTOUPDATE_EXCLUDE_CONTAINERS).
  const AUP = (PREFS.autoUpdate && typeof PREFS.autoUpdate === "object") ? PREFS.autoUpdate : {};
  const auEnabled = AUP.enabled === true;
  let auExclude = Array.isArray(AUP.exclude) ? AUP.exclude.map(String) : [];
  // withoutBackup lists the containers that update even when the fortress's
  // backup app could not back them up (AUTOUPDATE_WITHOUT_BACKUP).
  let auWithoutBackup = Array.isArray(AUP.withoutBackup) ? AUP.withoutBackup.map(String) : [];

  const UPDATE_PHRASES = [
    "aktualisierung anwenden", "auf dem neu", "nicht verfügbar", "wird geprüft",
    "up-to-date", "up to date", "update ready", "apply update", "not available",
    "rebuild ready",
  ];

  const LOG_ICON =
    '<svg class="sl-ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" ' +
    'stroke-linecap="round"><rect x="3" y="2" width="10" height="12" rx="1.5"/>' +
    '<line x1="5.4" y1="5.5" x2="10.6" y2="5.5"/><line x1="5.4" y1="8" x2="10.6" y2="8"/>' +
    '<line x1="5.4" y1="10.5" x2="9" y2="10.5"/></svg>';

  // GlimStone's drawings, handed over by shiplog.Docker.page from include/glyphs.php.
  const G = window.shiplogGlyphs;
  const WARN_ICON = G.Warning.replace("<svg ", '<svg class="sl-ico" ');
  const TPL_ICON = G.FileText.replace("<svg ", '<svg class="sl-ico" ');
  const VT = window.ShipLogVulnTiles;
  const WARN_G = `<span class="sl-g">${G.Warning}</span>`;

  const AUTO_OFF_ICON =
    '<svg class="sl-ico" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" ' +
    'stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
    '<path d="M13.3 7.2A5.4 5.4 0 0 0 4.1 4.1L3 5.2"/><path d="M3 2.6v2.6h2.6"/>' +
    '<path d="M2.7 8.8a5.4 5.4 0 0 0 9.2 3.1l1.1-1.1"/><path d="M13 13.4v-2.6h-2.6"/>' +
    '<line x1="2.2" y1="2.2" x2="13.8" y2="13.8"/></svg>';

  // The (i) of GlimStone's InfoBubble, the same as on the settings page.
  const INFO_ICON =
    '<svg class="sl-ico" viewBox="0 0 16 16" fill="none" aria-hidden="true">' +
    '<path class="glim-glyph-filled" fill="currentColor" fill-rule="evenodd" d="M0 0h16v16H0ZM8 3.5a1 1 0 1 0 0 2a1 1 0 1 0 0-2ZM7.2 7.6a.8.8 0 0 1 1.6 0v3.4a.8.8 0 0 1-1.6 0Z"/>' +
    '<g class="glim-glyph-line"><circle cx="8" cy="4.6" r="0.9" fill="currentColor"/><path d="M8 7v4.4" stroke="currentColor" stroke-width="1.3" stroke-linecap="round"/></g></svg>';

  const RISK_CLASS = { low: "low", medium: "mid", high: "high", critical: "crit", unknown: "grey" };

  // shiplog.Docker.page injects the d_* strings of Unraid's language as
  // window.shiplogI18n; EN is the fallback. The engine's risk reason is English.
  const EN = {
    changelog: "Changelog", clickHint: "click for the changelog", update: "Update",
    skips: "skips %n releases", newest: "newest %d",
    summary: "Summary", raw: "Changelog", source: "Source", close: "close", uptodate: "up to date",
    repository: "Repository",
    deprecated: "DEPRECATED",
    unmaintained: "Not maintained", unmaintainedHint: "No more updates. Consider migrating to a maintained alternative.",
    updateNow: "Update now", updateHint: "triggers Unraid's own update for this container",
    updateGone: "Couldn't find Unraid's update button. Use 'apply update' on the row.",
    confirmOne: "Update %s now?", askAll: "Really update all %n?",
    updatingOne: "Updating the container", updatingAll: "Updating all Containers",
    tplTitle: "Newer template in Community Applications",
    tplLead: "CA's template now has different options from your copy. Nothing changes on its own: edit the container in Unraid to take them over.",
    tplMine: "Your copy", tplCa: "Template in CA", tplMissing: "missing", tplEqual: "The same on both sides:",
    tplSame: "Your template has the same options as the one in CA.", tplNone: "CA has nothing to compare your template with.",
    tplNewer: "Newer template", tplNewerHint: "The template in CA has options your copy doesn't have. Click to see them.",
    tplHide: "Hide hint", tplHideHint: "Takes the hint off this container's row until the template in CA gets another option.",
    tplShow: "Show hint again", tplShowHint: "Puts the hint back on this container's row.",
    tpl: "Template", tplView: "View", tplHistory: "History",
    updateAll: "Update all", updateAllHint: "triggers Unraid's own update for every container with a pending update",
    none: "No changelog text found for this image. Open the repo (top-right) for the release notes.",
    noSource: "This image names no source repository, so ShipLog has no release notes to show. If the project keeps them on GitHub or in a changelog file, set that under \"source\" in its row on ShipLog's status page.",
    unraidStale: "Unraid still shows an update here, but this container already runs the newest image of its tag (checked %d). Unraid's display is out of date: click Check for Updates at the bottom of the Docker tab to clear it.",
    rateLimited: "GitHub's hourly rate limit was reached, so the release notes couldn't load. Add a GitHub token in ShipLog's settings (Sources) to raise it.",
    tokenGuide: "Token guide",
    pinned: "pinned", localimg: "local image",
    autoLabel: "Auto-update",
    autoHintOn: "Included in ShipLog's scheduled auto-update.",
    autoHintOff: "Left out of ShipLog's scheduled auto-update. Updating it by hand still works.",
    autoSaving: "Saving and restarting ShipLog…",
    autoFailed: "Couldn't save. Reload the page and try again.",
    autoSaved: "Saved",
    autoOffBadge: "Auto-update off",
    autoOffBadgeHint: "Left out of ShipLog's scheduled auto-update. Click to change.",
    newerPill: "pinned · newer %v",
    newerChipHint: "Newer version %v available. The tag is pinned, so change it to update.",
    newerNote: "Version %v is available. Change the tag to update.",
    newerWhy: "This container is pinned to %v, so pulling it again changes nothing and ShipLog never auto-updates it.",
    wobLabel: "Update without a backup",
    wobHintOn: "Updates even if the backup app couldn't back it up first.",
    wobHintOff: "Updates only after the backup app has backed it up.",
    heldTitle: "Waiting for a backup",
    heldNote: "ShipLog held back the last auto-update because the backup didn't finish: %s",
    rolledTitle: "Rolled back",
    rolledNote: "The last auto-update failed (%s), so ShipLog put the container back on its old image. Your appdata is untouched.",
    rolledUnpin: "Its template now points at the old image. To update again, remove the @sha256 part from the repository.",
    guardHint: "Click to see why.",
    vulnTitle: "Known vulnerabilities",
    vulnBadgeHint: "Known critical and high vulnerabilities in this container's image. Click for details.",
    vulnCrit_one: "%n critical",
    vulnCrit_other: "%n critical",
    vulnHigh_one: "%n high",
    vulnHigh_other: "%n high",
    vulnAnd: " and ",
    vulnRunning: "Known vulnerabilities in the running image: %v.",
    vulnInstalled: "Known vulnerabilities in the installed image: %v.",
    vulnNone: "The running image has no known critical or high vulnerabilities.",
    vulnNoneInstalled: "The installed image has no known critical or high vulnerabilities.",
    vulnCloses: "The newest image closes %v of them.",
    vulnClosesNone: "The newest image still has all of them.",
    vulnNewestUnknown: "The newest image comes without a package list, so ShipLog can't tell what the update closes.",
    vulnRaised: "Rated a step higher: the update closes %v.",
    vulnSystem: "ShipLog could only check the system packages inside the container.",
    vulnNoPackages: "ShipLog couldn't read a package list for this image, so it can't say which vulnerabilities it has.",
    vulnFailed: "The vulnerability database couldn't be reached. ShipLog tries again at the next check.",
    vulnFixed: "closed by the update",
    vulnMore: "and %n more",
    vulnChecked: "Checked %t, image %i.",
    vulnNoUpdate: "No update fixes these yet, because they are in the image the publisher builds. You can ask the project for a fixed image, or switch to another tag or image.",
    vulnWithFix: "%v with a fix available",
    vulnNoFix: "%v with no fix yet",
    vulnBoth: "%f with a fix available, %u with no fix yet",
    vulnNoFixCount: "%n no fix yet",
    vulnNoFixTag: "no fix yet",
    vulnFixTag: "fix available",
    vulnExplTag: "already exploited",
    vulnCritTag: "critical",
    vulnHighTag: "high",
    vulnExplHint: "On the list of CISA, the US cybersecurity agency, because it is already used in attacks.",
    vulnBaseEnded: "%b has had no security updates since %d. Only an image on a newer base gets its fixes.",
    vulnRaisedExpl: "Rated a step higher: the update closes a vulnerability that is already used in attacks.",
    reason_digest: "same tag, new image digest",
    reason_current: "up to date",
    reason_non_semver: "non-semver tags, cannot compare automatically",
    reason_major: "major version bump %1.x → %2.x (review breaking changes)",
    reason_minor: "minor version bump %1 → %2 (new features, review the changelog)",
    reason_patch: "patch version bump %1 → %2 (fixes only, low risk)",
    reason_pinned_newer: "pinned to %1, newer version %2 available, change the tag to update",
    reason_breaking_in: "breaking change flagged in %1 release notes (\"%2\"), review before updating",
    reason_breaking: "breaking change flagged in the release notes (\"%1\"), review before updating",
    reason_digest_pinned: "pinned by digest, updates only when the pin changes",
    reason_local: "no registry digest (built or loaded locally), not checked against a registry",
    reason_image_id: "referenced by image ID, no tag to compare",
    reason_removed: "image removed from the registry",
    reason_lookup_failed: "upstream lookup failed",
  };
  const I18N = (window.shiplogI18n && typeof window.shiplogI18n === "object") ? window.shiplogI18n : {};
  function T(k) { return I18N["d_" + k] || EN[k] || k; }

  // The page background's luminance tells a light Unraid theme from a dark one.
  function isLightBg() {
    try {
      const m = /(\d+),\s*(\d+),\s*(\d+)/.exec(getComputedStyle(document.body).backgroundColor);
      if (!m) return false;
      return (0.299 * +m[1] + 0.587 * +m[2] + 0.114 * +m[3]) / 255 > 0.5;
    } catch (e) { return false; }
  }

  function el(tag, cls, html) {
    const n = document.createElement(tag);
    if (cls) n.className = cls;
    if (html != null) n.innerHTML = html;
    return n;
  }
  // esc output lands in quoted attributes as well as in text, so quotes count.
  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }
  // A button's glyph and words, which TowerTorch's label mode shows or hides in docker.css.
  function labelled(glyph, words) {
    return `<span class="sl-g">${glyph}</span><span class="sl-l">${esc(words)}</span>`;
  }

  function ghLink(url, words, title, glyph) {
    const t = esc(title || words);
    return `<a class="sl-gh" href="${esc(url)}" target="_blank" rel="noopener" title="${t}" aria-label="${t}">${labelled(G[glyph || "ExternalLink"], words)}</a>`;
  }

  // renderMd escapes the whole release body before it rebuilds a few markdown
  // patterns as HTML, so no upstream HTML reaches innerHTML. Quotes stay literal
  // so the link patterns can stop at them; a URL therefore cannot break out of
  // the href attribute.
  function renderMd(md) {
    const decoded = String(md)
      .replace(/&nbsp;/gi, " ")
      .replace(/<\/?samp>/gi, "`") // [<samp>(5cd63)</samp>](url) reads as code
      .replace(/\r\n/g, "\n");
    const inline = (s) => s
      .replace(/\*\*([^*\n]+)\*\*/g, "<b>$1</b>")
      .replace(/`([^`\n]+)`/g, "<code>$1</code>")
      .replace(/\[([^\]\n]+)\]\((https?:\/\/[^\s)"']+)\)/g, '<a href="$2" target="_blank" rel="noopener">$1</a>')
      .replace(/(^|[^"'>=])(https?:\/\/[^\s<"']+)/g, '$1<a href="$2" target="_blank" rel="noopener">$2</a>');
    let html = "";
    let inList = false;
    const escaped = decoded.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" }[c]));
    for (const line of escaped.split("\n")) {
      const l = line.trim();
      const li = /^[-*]\s+(.*)$/.exec(l);
      if (li) {
        if (!inList) { html += "<ul>"; inList = true; }
        html += `<li>${inline(li[1])}</li>`;
        continue;
      }
      if (inList) { html += "</ul>"; inList = false; }
      const h = /^#{1,6}\s*(.*)$/.exec(l);
      if (h) {
        if (h[1]) html += `<div class="h">${inline(h[1])}</div>`;
        continue;
      }
      if (l === "") { html += '<div class="sp"></div>'; continue; }
      html += `<div>${inline(l)}</div>`;
    }
    if (inList) html += "</ul>";
    return html;
  }
  function norm(s) { return String(s || "").trim().toLowerCase(); }

  // The exclusion is saved the way the settings page saves it: a POST to
  // Unraid's /update.php merges the one key into shiplog.cfg and restarts the
  // engine. Docker's own name rule keeps the value safe in the sourced cfg.
  const AU_NAME_OK = /^[A-Za-z0-9][A-Za-z0-9_.-]*$/;
  function auIsExcluded(name) { return listed(auExclude, name); }
  function listed(list, name) {
    const n = norm(name);
    return !!n && list.some((x) => norm(x) === n);
  }
  function toggled(list, name, on) {
    const next = list.filter((x) => norm(x) !== norm(name));
    if (on) next.push(name);
    return next;
  }
  async function cfgSave(key, list) {
    const body = new URLSearchParams();
    body.set("#file", "shiplog/shiplog.cfg");
    body.set(key, list.join(","));
    body.set("#command", "/usr/local/emhttp/plugins/shiplog/scripts/rc.shiplog");
    body.set("#arg[1]", "restart");
    body.set("csrf_token", window.csrf_token || "");
    try {
      const res = await fetch("/update.php", { method: "POST", body });
      const txt = await res.text();
      // Unraid answers a POST with a bad CSRF token with an empty 200. Its
      // update.htm defines addLog either way, so only a call proves that the
      // restart ran and echoed its log lines.
      return res.ok && txt.indexOf("<script>addLog(") >= 0;
    } catch (e) { return false; }
  }
  async function auSave(name, excluded) {
    const next = toggled(auExclude, name, excluded);
    if (!(await cfgSave("AUTOUPDATE_EXCLUDE_CONTAINERS", next))) return false;
    auExclude = next;
    return true;
  }
  async function wobSave(name, on) {
    const next = toggled(auWithoutBackup, name, on);
    if (!(await cfgSave("AUTOUPDATE_WITHOUT_BACKUP", next))) return false;
    auWithoutBackup = next;
    return true;
  }
  function autoHint(excluded) {
    return T(excluded ? "autoHintOff" : "autoHintOn");
  }
  // The switch shows only while the scheduled auto-update runs. A pinned
  // container has nothing for it to apply, so its window shows the
  // newer-version note instead.
  function autoHTML(st) {
    const name = st.container && st.container.name;
    if (!auEnabled || !AU_NAME_OK.test(name || "") || newerVersion(st)) return "";
    const excluded = auIsExcluded(name);
    const hint = esc(autoHint(excluded));
    return `<span class="sl-aubar" data-au="${excluded ? "off" : "on"}">
        <span class="sl-au-ctl"><label class="sl-au-row">
          <input type="checkbox" class="sl-au-cb"${excluded ? "" : " checked"}>
          <span class="sl-au-track"></span><span>${esc(T("autoLabel"))}</span>
        </label>
        <span class="sl-au-info" tabindex="0" role="img" aria-label="${hint}" title="${hint}">${INFO_ICON}</span></span>
        <span class="sl-au-state" aria-live="polite"></span>
      </span>${wobHTML(name)}`;
  }
  // The second switch shows only while the fortress has a backup app on this
  // server, since only then does an update wait for a backup.
  function wobHTML(name) {
    if (!guards.backup) return "";
    const on = listed(auWithoutBackup, name);
    const hint = esc(T(on ? "wobHintOn" : "wobHintOff"));
    return `<span class="sl-aubar sl-wobbar" data-au="${on ? "on" : "off"}">
        <span class="sl-au-ctl"><label class="sl-au-row">
          <input type="checkbox" class="sl-au-cb sl-wob-cb"${on ? " checked" : ""}>
          <span class="sl-au-track"></span><span>${esc(T("wobLabel"))}</span>
        </label>
        <span class="sl-au-info" tabindex="0" role="img" aria-label="${hint}" title="${hint}">${INFO_ICON}</span></span>
        <span class="sl-au-state" aria-live="polite"></span>
      </span>`;
  }
  // A switch in the window says for a moment that it saved, and a failure
  // also comes as a toast where TowerTorch draws them (GlimStone, "Saving").
  function settled(state, ok) {
    const text = T(ok ? "autoSaved" : "autoFailed");
    state.textContent = text;
    if (ok) setTimeout(() => { if (state.textContent === text) state.textContent = ""; }, 2500);
    else if (window.TTTheme && window.TTTheme.toast) window.TTTheme.toast(text, "error");
  }
  // A touch screen shows no title, so a tap on an (i) puts its sentence into the
  // line under the switch and the next one takes it away. TowerTorch draws a
  // bubble for it instead.
  document.addEventListener("pointerup", (e) => {
    const info = e.pointerType !== "mouse" && e.target.closest(".sl-au-info");
    if (!info || document.documentElement.classList.contains("tt-popups-on")) return;
    const state = info.closest(".sl-aubar").querySelector(".sl-au-state"), hint = info.getAttribute("aria-label");
    state.textContent = state.textContent === hint ? "" : hint;
  });
  function wireWithoutBackup(b, st) {
    const cb = b.querySelector(".sl-wob-cb");
    if (!cb) return;
    cb.addEventListener("change", () => {
      const bar = b.querySelector(".sl-wobbar");
      const info = bar.querySelector(".sl-au-info"), state = bar.querySelector(".sl-au-state");
      const on = cb.checked;
      cb.disabled = true; bar.dataset.au = "saving"; state.textContent = T("autoSaving");
      wobSave(st.container.name, on).then((ok) => {
        cb.disabled = false;
        if (!ok) { cb.checked = !on; bar.dataset.au = "error"; settled(state, false); return; }
        bar.dataset.au = on ? "on" : "off";
        settled(state, true);
        const hint = T(on ? "wobHintOn" : "wobHintOff");
        info.title = hint; info.setAttribute("aria-label", hint);
      });
    });
  }

  // guards holds what the engine keeps about backups and rollbacks; backup
  // says whether the fortress has a backup app on this server.
  let guards = { backup: false, byName: {} };
  async function loadGuards() {
    try {
      const res = await fetch(`${PROXY}?path=guards`, { headers: { Accept: "application/json" } });
      if (!res.ok) return;
      const data = await res.json();
      const byName = {};
      (Array.isArray(data.guards) ? data.guards : []).forEach((g) => { if (g && g.name) byName[norm(g.name)] = g; });
      guards = { backup: data.backup === true, byName };
    } catch (e) {}
  }
  function guardOf(st) {
    const g = guards.byName[norm(st.container && st.container.name)];
    return g && (g.state === "no_backup" || g.state === "rolled_back") ? g : null;
  }
  function fillS(s, v) { return String(s).replace("%s", () => v); }
  function guardHTML(st) {
    const g = guardOf(st);
    if (!g) return "";
    if (g.state === "no_backup") {
      return `<div class="sl-unmaint-note sl-guard-note"><h4>${WARN_G}${esc(T("heldTitle"))}</h4><div>${esc(fillS(T("heldNote"), g.reason || ""))}</div></div>`;
    }
    return `<div class="sl-unmaint-note sl-guard-note"><h4>${WARN_G}${esc(T("rolledTitle"))}</h4>` +
      `<div>${esc(fillS(T("rolledNote"), g.reason || ""))}</div><div class="sl-newer-why">${esc(T("rolledUnpin"))}</div></div>`;
  }
  function guardBadge(st) {
    const g = guardOf(st);
    const a = el("a", "sl-autoff sl-guarded", `${WARN_ICON}<span>${esc(T(g.state === "no_backup" ? "heldTitle" : "rolledTitle"))}</span>`);
    a.href = "#";
    a.title = `ShipLog: ${T("guardHint")}`;
    a.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); openFor(a, st); });
    return a;
  }
  // The check is off unless the engine sent a report. Counts that are not known
  // say so instead of showing a zero, and a zero count is left out.
  const PLURAL = (() => { try { return new Intl.PluralRules(PREFS.lang || "en"); } catch (e) { return null; } })();
  function counted(kind, n) {
    const cat = PLURAL ? PLURAL.select(n) : (n === 1 ? "one" : "other");
    const s = I18N[`d_${kind}_${cat}`] || I18N[`d_${kind}_other`] || EN[`${kind}_${cat}`] || EN[`${kind}_other`];
    return String(s).replace("%n", () => String(n));
  }
  function severities(critical, high) {
    const parts = [];
    if (critical) parts.push(counted("vulnCrit", critical));
    if (high) parts.push(counted("vulnHigh", high));
    return parts;
  }
  function fillList(s, parts) { return String(s).replace("%v", () => parts.join(T("vulnAnd"))); }
  // The engine sends its reason as a code with values. An older row has only
  // the English text, which stays as it is.
  function riskReason(st) {
    const r = st && st.risk_code;
    const s = r && r.code ? (I18N["d_reason_" + r.code] || EN["reason_" + r.code]) : "";
    if (!s) return (st && st.risk_reason) || "";
    const args = Array.isArray(r.args) ? r.args : [];
    return String(s).replace(/%([12])/g, (m, i) => (args[i - 1] != null ? String(args[i - 1]) : m));
  }
  function vulnCount(st) {
    const v = st && st.vulns;
    return v && !v.reason ? (v.critical || 0) + (v.high || 0) : 0;
  }
  // The ones without a fix yet are part of critical and high. Only the rest,
  // which an update or a rebuild can close, colours the chip.
  function vulnSplit(v) {
    return {
      fc: (v.critical || 0) - (v.no_fix_critical || 0), fh: (v.high || 0) - (v.no_fix_high || 0),
      nc: v.no_fix_critical || 0, nh: v.no_fix_high || 0,
    };
  }
  function vulnSplitText(v) {
    const { fc, fh, nc, nh } = vulnSplit(v);
    const fix = severities(fc, fh).join(T("vulnAnd")), open = severities(nc, nh).join(T("vulnAnd"));
    if (fix && open) return T("vulnBoth").replace("%f", () => fix).replace("%u", () => open);
    return fix ? fillList(T("vulnWithFix"), [fix]) : fillList(T("vulnNoFix"), [open]);
  }
  function vulnFixes(st) {
    const v = st && st.vulns;
    return v && v.newest_known && isUpdate(st) ? (v.fixed_critical || 0) + (v.fixed_high || 0) : 0;
  }
  // What the update closes, or "" when nobody can tell or it is not an update.
  function vulnClosesLine(st) {
    const v = st.vulns;
    if (!isUpdate(st) || !vulnCount(st)) return "";
    if (!v.newest_known) return T("vulnNewestUnknown");
    if (!vulnFixes(st)) return T("vulnClosesNone");
    return fillList(T("vulnCloses"), severities(v.fixed_critical, v.fixed_high));
  }
  // A stopped container has no running image, only the one it would start.
  function running(st) { return !st.container || st.container.state === "running"; }
  function vulnRaisedHTML(st) {
    const v = st.vulns;
    if (!st.vuln_raised || !v || !isUpdate(st)) return "";
    const why = v.fixed_exploited ? T("vulnRaisedExpl") : fillList(T("vulnRaised"), severities(v.fixed_critical, 0));
    return `<div class="sl-raised">${esc(why)}</div>`;
  }
  // The section stays folded to its counts, so the release notes below it stay
  // in view. A click opens the details.
  function vulnHTML(st) {
    const v = st && st.vulns;
    if (!v) return "";
    const title = `<h4>${esc(T("vulnTitle"))}</h4>`;
    if (v.reason) {
      return `<div class="sl-sec sl-vulns">${title}<div>${esc(T(v.reason === "lookup_failed" ? "vulnFailed" : "vulnNoPackages"))}</div>${vulnChecked(st)}</div>`;
    }
    if (!vulnCount(st)) {
      return `<div class="sl-sec sl-vulns">${title}<div>${esc(T(running(st) ? "vulnNone" : "vulnNoneInstalled"))}</div>${VT.base(v, T)}${vulnChecked(st)}</div>`;
    }
    const counts = fillList(T(running(st) ? "vulnRunning" : "vulnInstalled"), [vulnSplitText(v)]);
    const lines = [vulnClosesLine(st), !isUpdate(st) ? T("vulnNoUpdate") : "", v.scope === "system" ? T("vulnSystem") : ""].filter(Boolean);
    const list = Array.isArray(v.items) ? v.items : [];
    const more = vulnCount(st) - list.length;
    return `<details class="sl-sec sl-vulns"><summary>${title}<span class="sl-vns" title="${esc(counts)}">${VT.counts(v, T, isUpdate(st))}</span>${VT.base(v, T)}</summary>` +
      lines.map((l) => `<div>${esc(l)}</div>`).join("") +
      VT.list(list, T, isUpdate(st), G) +
      (more > 0 ? `<div class="sl-vuln-more">${esc(T("vulnMore").replace("%n", () => String(more)))}</div>` : "") +
      vulnChecked(st) + "</details>";
  }
  // When the check ran and on which image, so a list from before an update
  // reads as such.
  function vulnChecked(st) {
    const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec((st && st.checked_at) || "");
    const c = (st && st.container) || {};
    const img = String(c.digest || c.image_id || "").replace(/^sha256:/, "").slice(0, 12);
    if (!m || !img) return "";
    const at = `${m[3]}.${m[2]}.${m[1]} ${m[4]}:${m[5]}`;
    return `<div class="sl-vuln-checked">${esc(T("vulnChecked").replace("%t", () => at).replace("%i", () => img))}</div>`;
  }
  function vulnBadge(st) {
    const v = st.vulns;
    const { fc, fh, nc, nh } = vulnSplit(v);
    const fix = severities(fc, fh).join(" · ");
    const open = nc + nh ? (fix ? "· " : "") + T("vulnNoFixCount").replace("%n", () => String(nc + nh)) : "";
    const expl = VT.chip(v, T);
    const words = expl ? `<span>${esc(expl)}</span>` : (fix ? `<span>${esc(fix)}</span>` : "") + (open ? `<span class="sl-vuln-nofix">${esc(open)}</span>` : "");
    const a = el("a", "sl-autoff sl-vuln" + (expl || fc ? " sl-vuln-crit" : fh ? "" : " sl-vuln-quiet"), WARN_ICON + words);
    a.href = "#";
    const counts = fillList(T(running(st) ? "vulnRunning" : "vulnInstalled"), [vulnSplitText(v)]);
    a.title = ["ShipLog: " + T("vulnBadgeHint"), counts, vulnClosesLine(st)].filter(Boolean).join(" ");
    a.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); openFor(a, st); });
    return a;
  }

  function wireAuto(b, st) {
    const cb = b.querySelector(".sl-au-cb");
    if (!cb) return;
    cb.addEventListener("change", () => {
      const bar = b.querySelector(".sl-aubar");
      const info = bar.querySelector(".sl-au-info"), state = bar.querySelector(".sl-au-state");
      const excluded = !cb.checked;
      cb.disabled = true; bar.dataset.au = "saving"; state.textContent = T("autoSaving");
      auSave(st.container.name, excluded).then((ok) => {
        cb.disabled = false;
        if (!ok) { cb.checked = !cb.checked; bar.dataset.au = "error"; settled(state, false); return; }
        bar.dataset.au = excluded ? "off" : "on";
        settled(state, true);
        const hint = autoHint(excluded);
        info.title = hint; info.setAttribute("aria-label", hint);
        refreshAutoBadges();
      });
    });
  }
  // The pill only shows while auto-update is on; it opens the window whose
  // switch changes it.
  function autoBadge(st) {
    const a = el("a", "sl-autoff sl-noauto", `${AUTO_OFF_ICON}<span>${esc(T("autoOffBadge"))}</span>`);
    a.href = "#";
    a.title = `ShipLog: ${T("autoOffBadgeHint")}`;
    a.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); openFor(a, st); });
    return a;
  }
  function templateBadge(st) {
    const a = el("a", "sl-autoff sl-tplnew", `${TPL_ICON}<span>${esc(T("tplNewer"))}</span>`);
    a.href = "#";
    a.title = `ShipLog: ${T("tplNewerHint")}`;
    a.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); openFor(a, st); });
    return a;
  }
  function refreshAutoBadges() {
    for (const tr of findRows()) {
      const row = tr.querySelector(".sl-chiprow");
      const st = row && byName[norm(rowName(tr))];
      if (!st) continue;
      const want = auEnabled && auIsExcluded(st.container && st.container.name);
      const have = row.querySelector(":scope > .sl-noauto");
      if (want && !have) row.appendChild(autoBadge(st));
      else if (!want && have) have.remove();
    }
  }

  function refreshTemplateBadges() {
    for (const tr of findRows()) {
      const row = tr.querySelector(".sl-chiprow");
      const st = row && byName[norm(rowName(tr))];
      if (!st) continue;
      const have = row.querySelector(":scope > .sl-tplnew");
      if (st.template_new && !have) row.appendChild(templateBadge(st));
      else if (!st.template_new && have) have.remove();
    }
  }

  function hintHTML(st) {
    const h = window.ShipLogTemplateDrift.hint(st);
    if (!h) return "";
    return `<span class="sl-tpl-hint"><a class="sl-gh" href="#" role="button" title="${esc(T(h.title))}">${labelled(G[h.glyph], T(h.words))}</a>` +
      `<span class="sl-au-state" aria-live="polite"></span></span>`;
  }
  async function hintSave(name, method) {
    const body = new URLSearchParams({ path: "template-hidden", method, data: JSON.stringify({ name }), csrf_token: window.csrf_token || "" });
    try {
      const res = await fetch(PROXY, { method: "POST", body });
      // Unraid answers a POST with a bad CSRF token with an empty 200.
      return res.ok && typeof (await res.json()).hidden === "boolean";
    } catch (e) { return false; }
  }
  function wireHint(b, st) {
    const box = b.querySelector(".sl-tpl-hint");
    if (!box) return;
    const btn = box.querySelector("a"), state = box.querySelector(".sl-au-state");
    let saving = false;
    const press = async (e) => {
      e.preventDefault(); e.stopPropagation();
      if (saving) return;
      saving = true;
      const name = st.container.name, method = window.ShipLogTemplateDrift.hint(st).method;
      const ok = await hintSave(name, method);
      saving = false;
      settled(state, ok);
      if (!ok) return;
      // The list may have been loaded anew while the window was open.
      for (const s of [st, byName[norm(name)]]) {
        if (s) { s.template_new = method === "DELETE"; s.template_hidden = method === "PUT"; }
      }
      const h = window.ShipLogTemplateDrift.hint(st);
      btn.title = T(h.title);
      btn.querySelector(".sl-g").innerHTML = G[h.glyph];
      btn.querySelector(".sl-l").textContent = T(h.words);
      refreshTemplateBadges();
    };
    btn.addEventListener("click", press);
    btn.addEventListener("keydown", (e) => { if (e.key === " ") press(e); });
  }

  function hasUpdate(st) {
    const k = st && st.kind;
    return k && k !== "none";
  }
  // newerVersion returns the version a pinned container could move to by
  // changing its tag. Unraid's own verdict still wins when it sees an update.
  function newerVersion(st) {
    if (!st || typeof st.newer_version !== "string" || isUpdate(st)) return "";
    return st.newer_version.trim();
  }
  // A function replacement keeps a "$&" in a version from expanding.
  function fillV(s, v) { return String(s).replace("%v", () => v); }

  function riskClass(st) { return RISK_CLASS[st && st.risk] || "grey"; }

  // unraidVerdict reads Unraid's own live verdict from its global docker[] array,
  // so ShipLog follows what the Docker tab shows. Returns "update", "current" or
  // "unknown".
  function unraidVerdict(name) {
    try {
      const list = window.docker;
      if (!Array.isArray(list) || !name) return "unknown";
      const nn = norm(name);
      const d = list.find((x) => x && norm(x.name) === nn);
      if (!d || d.update == null || d.update === "") return "unknown";
      const u = Number(d.update);
      if (u === 1) return "update";
      if (u === 0) return "current";
      return "unknown";
    } catch (e) { return "unknown"; }
  }

  // engineCurrent reports that the engine found the container running the image
  // behind its own tag. Unraid compares against the digest it pulled last, so
  // once a container is updated some other way it keeps flagging an update that
  // a pull would not change.
  function engineCurrent(st) {
    const d = st && st.newest_digest;
    return !!d && st.kind === "none" && !!st.container && st.container.digest === d;
  }
  function unraidStale(st) {
    return unraidVerdict(st && st.container && st.container.name) === "update" && engineCurrent(st);
  }

  // Unraid's verdict wins when it has one, unless the engine saw that a pull
  // would change nothing.
  function isUpdate(st) {
    const uv = unraidVerdict(st && st.container && st.container.name);
    if (uv === "update") return !engineCurrent(st);
    if (uv === "current") return false;
    return hasUpdate(st);
  }

  // versionCore mirrors the engine's model.VersionCore, so "v10.3.5",
  // "release-10.3.5" and "10.3.5+build.7" all read as 10.3.5.
  function versionCore(t) {
    const s = String(t == null ? "" : t).trim();
    const m = /^(?:release-)?[vV]?(?=\d)/.exec(s);
    return m ? s.slice(m[0].length).replace(/\+.*$/, "") : s;
  }
  function sameVersion(a, b) { return versionCore(a) === versionCore(b); }

  // A container without an upstream to check gets a grey dot and its own label
  // instead of a green "up to date".
  function noUpstream(st) {
    const c = (st && st.container) || {};
    return !!(c.pinned_digest || c.is_local || !c.repo);
  }
  function noUpstreamLabel(st) {
    const c = (st && st.container) || {};
    return c.is_local ? T("localimg") : T("pinned");
  }

  // kindLabel returns labels such as "MAJOR" or "2× MINOR".
  function kindLabel(st) {
    const k = (st.kind || "unknown").toUpperCase();
    const cl = st.changelog;
    const skipped = cl && cl.skipped_count > 1 ? cl.skipped_count + "× " : "";
    return skipped + k;
  }

  let byName = {}; // lower-cased name -> UpdateStatus

  function index(list) {
    byName = {};
    (list || []).forEach((st) => {
      const n = norm(st.container && st.container.name);
      if (n) byName[n] = st;
    });
  }

  async function load() {
    if (DEMO) { index(DEMO_DATA); return true; }
    try {
      const res = await fetch(PROXY, { headers: { Accept: "application/json" } });
      if (!res.ok) { console.warn(`${TAG} proxy ${res.status}`); return false; }
      const data = await res.json();
      if (data && data.error) { console.warn(`${TAG} engine: ${data.error}`); return false; }
      index(Array.isArray(data) ? data : []);
      await loadGuards();
      return true;
    } catch (e) {
      console.warn(`${TAG} proxy unreachable`, e);
      return false;
    }
  }

  // A Folder View header row is not a container; its update cell aggregates the
  // folder.
  function isFolderHeader(tr) {
    return !!(tr.classList.contains("folder") ||
      tr.querySelector(":scope > td.folder-name, :scope > td.folder-update"));
  }

  function findRows() {
    // Folder View re-emits the members of an expanded folder as tr.folder-element;
    // collapsed members have no update cell and get tagged once they appear.
    const candidates = [
      "#docker_list tr.sortable, #docker_list tr.folder-element",
      "#docker_list > tr",
      "table#docker_containers tbody tr",
      "table.tablesorter tbody tr",
      "div.tabs table tbody tr",
      "table tbody tr",
    ];
    for (const sel of candidates) {
      const rows = Array.from(document.querySelectorAll(sel)).filter((tr) =>
        !isFolderHeader(tr) &&
        // An unknown skin still shows an icon image and some text.
        (tr.querySelector("td.ct-name, td.updatecolumn") ||
          (tr.querySelector("img") && tr.textContent.trim().length > 1)));
      if (rows.length) return rows;
    }
    return [];
  }
  function rowName(tr) {
    const appname = tr.querySelector("td.ct-name .appname");
    if (appname && appname.textContent.trim()) return appname.textContent.trim().slice(0, 60);
    const id = tr.id || "";
    if (/^ct-/.test(id)) return id.slice(3).slice(0, 60);
    const img = tr.querySelector("img");
    const cell = img ? img.closest("td") || tr : tr;
    const a = cell.querySelector("a");
    const name = a && a.textContent.trim()
      ? a.textContent.trim()
      : (cell.textContent || tr.textContent).trim().split("\n")[0].trim();
    return name.slice(0, 60);
  }
  function findUpdateCell(tr) {
    const direct = tr.querySelector("td.updatecolumn:not(.folder-update)");
    if (direct) return direct;
    const cells = Array.from(tr.querySelectorAll("td"));
    for (const td of cells) {
      if (UPDATE_PHRASES.some((p) => td.textContent.toLowerCase().includes(p))) return td;
    }
    return cells[cells.length - 1] || tr;
  }

  let open = null;
  function close() {
    if (open) {
      if (open._ro) { try { open._ro.disconnect(); } catch (e) {} }
      if (open._backdrop) { try { open._backdrop.remove(); } catch (e) {} }
      open.remove();
      open = null;
    }
  }

  function bubbleHTML(st) {
    const c = st.container || {};
    const cl = st.changelog || {};
    const upd = isUpdate(st);
    const seUpd = hasUpdate(st); // the engine's view, which carries the risk detail
    // An update Unraid flags but the engine did not grade, such as a rebuild,
    // counts as low.
    const nv = newerVersion(st);
    const rc = upd ? (seUpd ? riskClass(st) : "low") : (nv ? "info" : (noUpstream(st) ? "grey" : "ok"));
    const verLike = (t) => /^v?\d+\.\d+/.test(t || "");
    const entries = Array.isArray(cl.entries) ? cl.entries : [];
    // A tag like "latest" is not a version, so the running version the engine
    // remembers comes first.
    const shortDig = (d) => (d ? d.replace(/^sha256:/, "").slice(0, 12) : "");
    const cur = (verLike(st.running_version) ? st.running_version : "")
      || (verLike(c.tag) ? c.tag : "")
      // A digest pin without a tag shows the pin, not "latest".
      || (c.tag || shortDig(c.pinned_digest) || "latest");
    // The end of the changelog span is the version behind a rolling tag, when
    // the engine could prove it.
    const next = (verLike(st.newest_tag) ? st.newest_tag : "")
      || (verLike(cl.to_tag) ? cl.to_tag : "");
    const fmtDate = (iso) => {
      const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso || "");
      // A changelog file section without a date carries Go's zero time.
      return m && m[1] !== "0001" ? `${m[3]}.${m[2]}.${m[1]}` : ""; // DD.MM.YYYY
    };
    const relDate = entries[0] ? fmtDate(entries[0].published_at) : "";
    // checked_at carries the server's local time, which is what the user reads.
    const fmtStamp = (iso) => {
      const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(iso || "");
      return m ? `${m[3]}.${m[2]}.${m[1]} ${m[4]}:${m[5]}` : "";
    };
    // An up-to-date container carries no version jump line, and neither does an
    // update only Unraid flags, since the engine's reason then reads "up to date".
    let jump = upd && seUpd ? (cl.skipped_count > 1 ? T("skips").replace("%n", cl.skipped_count) : riskReason(st)) : "";
    if (relDate) jump = (jump ? jump + " · " : "") + T("newest").replace("%d", relDate);

    let summary = "";
    if (cl.summary && (cl.summary.bullets || cl.summary.breaking)) {
      const lis = []
        .concat((cl.summary.breaking || []).map((t) => `<li class="sl-warn">${WARN_G}${esc(t)}</li>`))
        .concat((cl.summary.bullets || []).map((t) => `<li>${esc(t)}</li>`))
        .join("");
      summary = `<div class="sl-sec"><h4>⚡ ${esc(T("summary"))} <span class="sl-ai">AI · ${esc(cl.summary.model || "Ollama")}</span></h4><ul>${lis}</ul></div>`;
    }

    // The button links to the repo root, because the engine's compare URL is
    // broken for :latest.
    const ghFromImage = (r) => {
      const m = /^ghcr\.io\/([^/]+)\/([^/:@]+)/.exec(r || "");
      return m ? "https://github.com/" + m[1] + "/" + m[2] : "";
    };
    const repoRoot = (u) => {
      const m = /^(https?:\/\/[^/]+\/[^/]+\/[^/]+)/.exec(u || "");
      return m ? m[1].replace(/\.git$/, "") : "";
    };
    const href = repoRoot(c.source) || repoRoot(cl.url) || ghFromImage(c.repo || c.image);
    // A changelog file is linked as it is, since its repo root may not exist
    // on a raw host.
    const gh = cl.provider === "file" && cl.url ? ghLink(cl.url, T("changelog")) : href ? ghLink(href, T("repository")) : "";
    const tpl = window.ShipLogTemplateDrift ? window.ShipLogTemplateDrift.buttons(st.template, T, ghLink) : "";
    const tplNote = window.ShipLogTemplateDrift ? window.ShipLogTemplateDrift.html(st.template, T, hintHTML(st)) : "";
    const src = cl.source ? `${esc(T("source"))}: ${esc(cl.source)}` : "";

    let raw = "";
    if (cl.rate_limited) {
      raw = `<div class="sl-sec"><div style="color:var(--sl-dim2)">${esc(T("rateLimited"))}</div><div class="sl-sec-act">${ghLink("https://github.com/junkerderprovinz/shiplog#github-token", T("tokenGuide"))}</div></div>`;
    } else if (entries.length) {
      raw = entries.map((e) => {
        const d = fmtDate(e.published_at);
        const meta = d ? ` <span class="sl-ai">${esc(d)}</span>` : "";
        const link = e.url ? `<a class="sl-relx" href="${esc(e.url)}" target="_blank" rel="noopener" aria-label="${esc(e.tag || T("changelog"))}">${G.ExternalLink}</a>` : "";
        return `<div class="sl-sec sl-rel"><h4>${esc(e.tag || T("raw"))}${meta}</h4>${link}<div class="sl-raw">${renderMd((e.body || "").trim())}</div></div>`;
      }).join("");
    } else if (cl.raw) {
      raw = `<div class="sl-sec"><h4>${esc(T("raw"))}</h4><div class="sl-raw">${renderMd(cl.raw)}</div></div>`;
    } else if (!summary) {
      // Without a link there is no repo to point at.
      raw = `<div class="sl-sec"><div class="sl-none" style="color:var(--sl-dim2)">${esc(T(gh ? "none" : "noSource"))}</div></div>`;
    }

    // A rebuild of the same version shows just the version.
    const haveNext = next && !sameVersion(next, cur);
    const verHdr = (upd && haveNext) ? `${esc(cur)} → <b>${esc(next)}</b>` : `<b>${esc(cur)}</b>`;
    const pillTxt = upd
      ? esc(seUpd ? kindLabel(st) : T("update"))
      : esc(nv ? fillV(T("newerPill"), nv) : (noUpstream(st) ? noUpstreamLabel(st) : T("uptodate")));

    // A critical pill shows the warning glyph instead of the dot.
    const dotOrWarn = rc === "crit" ? WARN_G : '<span class="sl-dot"></span>';
    return `
      <div class="sl-bh">
        <span class="sl-bh-left"><span class="sl-ver">${verHdr}</span>
        <span class="sl-pill sl-${rc}">${dotOrWarn}${pillTxt}</span>
        ${st.unmaintained ? `<span class="sl-pill sl-unmaint" title="${esc(st.unmaintained_reason || T("unmaintained"))}">${WARN_G}${esc(T("unmaintained"))}</span>` : ""}
        ${!st.unmaintained && st.ca_deprecated ? `<span class="sl-pill sl-dep" title="${esc(st.ca_deprecated_note || T("deprecated"))}">${WARN_G}${esc(T("deprecated"))}</span>` : ""}</span>
        ${autoHTML(st)}
        <span class="sl-jump" title="${esc(jump)}">${esc(jump)}</span>
        <span class="sl-bh-right">${upd ? `<a class="sl-upd" href="#" title="${esc(T("updateHint"))}">${labelled(G.Sync, T("updateNow"))}</a>` : ""}${tpl}${gh}<span class="sl-x" role="button" tabindex="0" aria-label="${esc(T("close"))}" title="${esc(T("close"))}">${G.Close}</span></span>
      </div>
      ${st.unmaintained ? `<div class="sl-unmaint-note"><h4>${WARN_G}${esc(T("unmaintained"))}</h4>${esc(st.unmaintained_reason || T("unmaintained"))}. ${esc(T("unmaintainedHint"))}</div>` : ""}
      ${!st.unmaintained && st.ca_deprecated ? `<div class="sl-unmaint-note sl-dep-note"><h4>${WARN_G}${esc(T("deprecated"))}</h4>${esc(st.ca_deprecated_note || T("deprecated"))}</div>` : ""}
      ${nv ? `<div class="sl-unmaint-note sl-newer-note"><h4>${esc(T("pinned"))}</h4><div>${esc(fillV(T("newerNote"), nv))}</div><div class="sl-newer-why">${esc(fillV(T("newerWhy"), cur))}</div></div>` : ""}
      ${unraidStale(st) ? `<div class="sl-unmaint-note sl-newer-note sl-stale-note">${esc(T("unraidStale").replace("%d", () => fmtStamp(st.checked_at)))}</div>` : ""}
      ${vulnRaisedHTML(st)}${guardHTML(st)}${tplNote}${vulnHTML(st)}${summary}${raw}
      ${src ? `<div class="sl-bf"><span>${src}</span></div>` : ""}`;
  }

  // "Update now" runs Unraid's own update path and never touches the Docker
  // socket. Without the confirmation it hands openDocker() the command Unraid's
  // own confirm callback runs, so no dialog is ever clicked programmatically.

  // clickNativeAnchor clicks the row's own "apply update" or "rebuild ready" link.
  function clickNativeAnchor(name) {
    if (!name) return false;
    for (const tr of findRows()) {
      if (norm(rowName(tr)) !== norm(name)) continue;
      const cell = findUpdateCell(tr);
      if (!cell) return false;
      const cands = Array.from(cell.querySelectorAll("a[onclick],a[href],span[onclick],[onclick]"))
        .filter((n) => !n.closest(".sl-chip") && !n.closest(".sl-chiprow"));
      const blob = (n) => norm(n.textContent) + " " + norm(n.getAttribute("onclick") || "");
      const apply = cands.find((n) => /apply update|aktualisierung anwenden|rebuild ready|applyupdate|updatecontainer|installupdate|installxml/.test(blob(n)));
      const target = apply || cands.find((n) => /update|aktualisier/.test(blob(n)));
      if (target) { target.click(); return true; }
      return false;
    }
    return false;
  }

  // anchorName reads the name from a native update link's updateContainer('<name>')
  // call, else from its row.
  function anchorName(a) {
    const oc = a.getAttribute("onclick") || "";
    const m = /updateContainer\(\s*['"]([^'"]+)['"]/i.exec(oc);
    if (m) return m[1];
    const tr = a.closest ? a.closest("tr") : null;
    return tr ? rowName(tr) : "";
  }

  function runNativeUpdateNoConfirm(name) {
    if (!name) return false;
    if (typeof window.openDocker === "function") {
      try {
        window.openDocker("update_container " + encodeURIComponent(name), T("updatingOne"), "", "loadlist");
        return true;
      } catch (e) { /* fall back to the native link */ }
    }
    return clickNativeAnchor(name);
  }

  function runNativeUpdateWithConfirm(name) {
    if (!name) return false;
    if (typeof window.updateContainer === "function") {
      try { window.updateContainer(name); return true; } catch (e) {}
    }
    return clickNativeAnchor(name);
  }

  // With a silent update, the row logo shows a spinner while the hidden log is up.
  // It is painted only once the log exists, so a cancelled confirm leaves none
  // behind. Unraid's re-render of the table drops it, so every mutation paints it
  // again for the names still updating.
  const updatingNames = new Set(); // lower-cased names
  let spinLive = false;            // the hidden log exists
  function armSpin(names) {
    const arr = Array.isArray(names) ? names : (names ? [names] : []);
    for (const nm of arr) { const n = norm(nm); if (n) updatingNames.add(n); }
    if (spinLive) refreshSpinners();
  }
  // The logo in td.ct-name is also Unraid's start/stop menu trigger.
  function rowIconHost(tr) {
    const cell = tr.querySelector("td.ct-name");
    if (!cell) return null;
    const img = cell.querySelector("img");
    if (img && img.parentElement) return img.parentElement;
    return cell.querySelector("span.hand") || cell;
  }
  function applySpinner(host) {
    if (!host || host.querySelector(":scope > .sl-spin")) return;
    try { if (getComputedStyle(host).position === "static") host.classList.add("sl-spinhost"); }
    catch (e) { host.classList.add("sl-spinhost"); }
    const ov = el("span", "sl-spin", '<span class="sl-spin-ring"></span>');
    ov.setAttribute("aria-hidden", "true");
    host.appendChild(ov);
  }
  function stripSpinner(host) {
    if (!host) return;
    const ov = host.querySelector(":scope > .sl-spin");
    if (ov) ov.remove();
    host.classList.remove("sl-spinhost");
  }
  function refreshSpinners() {
    if (!spinLive || !updatingNames.size) return;
    for (const tr of findRows()) {
      const host = rowIconHost(tr);
      if (updatingNames.has(norm(rowName(tr)))) applySpinner(host);
      else stripSpinner(host);
    }
  }
  function spinLogAppeared() { if (!spinLive) { spinLive = true; refreshSpinners(); } }
  function clearSpinners() {
    spinLive = false;
    updatingNames.clear();
    document.querySelectorAll(".sl-spin").forEach((n) => n.remove());
    document.querySelectorAll(".sl-spinhost").forEach((n) => n.classList.remove("sl-spinhost"));
  }
  // The containers Unraid's bulk update acts on.
  function pendingUpdateNames() {
    try {
      const list = window.docker;
      if (!Array.isArray(list)) return [];
      return list.filter((d) => d && Number(d.update) === 1).map((d) => d && d.name).filter(Boolean);
    } catch (e) { return []; }
  }

  // armSilentLogHide hides Unraid's progress log for a silent update and frees the
  // scroll lock. It acts only once the log exists, so a confirm dialog keeps its
  // backdrop. Unraid enables the log's Done button only on completion; clicking
  // it then runs Unraid's own teardown and reload, without any text match. The
  // shared dialog node gets no inline style, and a cap reveals a log that never
  // finishes.
  let silentArm = null;
  function armSilentLogHide(names) {
    armSpin(names);
    if (silentArm) return;
    let obs = null, poll = 0, cap = 0, armedBody = false, sawDisabled = false;
    const stop = () => {
      try { obs && obs.disconnect(); } catch (e) {}
      clearInterval(poll); clearTimeout(cap);
      document.body.classList.remove("sl-hide-nchan");
      clearSpinners();
      silentArm = null;
    };
    const tick = () => {
      // #swaltext tells the log from a confirm dialog that reuses the same node,
      // so a confirm is never hidden or dismissed.
      const log = document.querySelector(".sweet-alert.nchan");
      if (!log || !log.querySelector("#swaltext")) return;
      if (!armedBody) { document.body.classList.add("sl-hide-nchan"); armedBody = true; }
      spinLogAppeared();
      // Only a real change touches the class, so this cannot feed an observer.
      if (document.body.classList.contains("stop-scrolling")) document.body.classList.remove("stop-scrolling");
      const done = log.querySelector("button.confirm");
      if (!done) return;
      if (done.disabled) { sawDisabled = true; return; }
      if (sawDisabled) { done.click(); stop(); }
    };
    silentArm = { stop };
    try {
      obs = new MutationObserver(tick);
      // Attributes are not observed, so the body class written in tick() cannot
      // feed the observer; the poll catches the Done button's disabled flag.
      obs.observe(document.body, { childList: true, subtree: true });
    } catch (e) {}
    poll = setInterval(tick, 400);
    cap = setTimeout(stop, 15 * 60 * 1000);
    tick();
  }

  // markCurrent redraws a row's chip as up to date without waiting for the
  // engine's next sweep.
  function markCurrent(name) {
    const st = byName[norm(name)];
    if (!st) return;
    st.kind = "none";
    for (const tr of findRows()) {
      if (norm(rowName(tr)) !== norm(name)) continue;
      const cell = findUpdateCell(tr);
      if (!cell) continue;
      cell.querySelectorAll(".sl-chiprow").forEach((n) => n.remove());
      cell.removeAttribute(MARK);
    }
    tagRows();
  }

  // armUpdateCheck asks the engine, once Unraid's update log is done, whether each
  // container runs the digest ShipLog offered, since Unraid reports done even
  // when the pull failed. The engine sends a notification for a miss.
  const checking = new Set(); // lower-cased names with a check armed
  function armUpdateCheck(names) {
    const arr = Array.isArray(names) ? names : (names ? [names] : []);
    const targets = arr.map((nm) => {
      const st = byName[norm(nm)];
      if (!st || !st.newest_digest || checking.has(norm(nm))) return null;
      return { name: st.container.name, digest: st.newest_digest };
    }).filter(Boolean);
    if (!targets.length) return;
    targets.forEach((t) => checking.add(norm(t.name)));
    let sawDisabled = false;
    const release = () => {
      clearInterval(poll); clearTimeout(cap);
      targets.forEach((t) => checking.delete(norm(t.name)));
    };
    const fire = () => {
      release();
      targets.forEach(async (t) => {
        try {
          const q = `?applied=${encodeURIComponent(t.name)}&digest=${encodeURIComponent(t.digest)}`;
          const res = await fetch(PROXY + q, { headers: { Accept: "application/json" } });
          const data = res.ok ? await res.json() : null;
          if (data && data.applied) markCurrent(t.name);
        } catch (e) {}
      });
    };
    // The Done button turning from disabled to enabled marks the end in both the
    // visible and the silent log; #swaltext tells the log from a confirm dialog.
    const tick = () => {
      const log = document.querySelector(".sweet-alert.nchan");
      const done = log && log.querySelector("#swaltext") ? log.querySelector("button.confirm") : null;
      if (!done) return;
      if (done.disabled) sawDisabled = true;
      else if (sawDisabled) fire();
    };
    const poll = setInterval(tick, 500);
    const cap = setTimeout(release, 15 * 60 * 1000);
  }

  // Under TowerTorch's rainbow each button of the window lights up in a palette
  // position of its own, as GlimStone's takePageHue() does in an app.
  function tintButtons(b) {
    const tt = window.TTTheme;
    let rainbow = false;
    try { rainbow = localStorage.getItem("tt.rainbow") === "1" && localStorage.getItem("tt.theming") !== "0"; } catch (e) {}
    if (!rainbow || !tt || !tt.rbColor || !document.documentElement.classList.contains("tt-popups-on")) return;
    const accent = getComputedStyle(document.documentElement).getPropertyValue("--tt-accent").trim() || "#FCC419";
    b.querySelectorAll(".sl-gh, .sl-x, .sl-relx").forEach((n, i) => n.style.setProperty("--sl-tint", tt.rbColor(i, accent)));
  }

  // In reactive mode a button keeps the width it has with its words open, as
  // TowerTorch's and GlimStone's reactive buttons do, so the words open inside it
  // and a row that wraps never moves it out from under the pointer. The width is
  // read with the words open and no transition running, and held as --sl-btn-w.
  function holdWidth(b, reactive) {
    if (!reactive) { b.style.removeProperty("--sl-btn-w"); b.removeAttribute("data-sl-fit"); return; }
    if (!b.isConnected || !b.getClientRects().length) return;
    b.setAttribute("data-sl-still", "");
    b.style.removeProperty("--sl-btn-w");
    b.setAttribute("data-sl-measure", "");
    const open = b.offsetWidth;
    b.removeAttribute("data-sl-measure");
    const rest = b.offsetWidth, cs = getComputedStyle(b);
    let w = open;
    if (cs.boxSizing !== "border-box") {
      w -= (parseFloat(cs.paddingLeft) || 0) + (parseFloat(cs.paddingRight) || 0) + (parseFloat(cs.borderLeftWidth) || 0) + (parseFloat(cs.borderRightWidth) || 0);
    }
    b.style.setProperty("--sl-btn-w", Math.ceil(w) + "px");
    if (open > rest) b.setAttribute("data-sl-fit", ""); else b.removeAttribute("data-sl-fit");
    // The still mark goes once the button has its resting style, or its words would fade out.
    void b.offsetWidth;
    b.removeAttribute("data-sl-still");
  }
  // The bubble's buttons are measured once it is shown and when their words change.
  function holdBubble(b) {
    const reactive = () => document.documentElement.classList.contains("tt-popups-on") && document.documentElement.getAttribute("data-tt-labels-buttons") === "reactive";
    const ro = window.ResizeObserver ? new ResizeObserver((es) => es.forEach((e) => holdWidth(e.target, reactive()))) : null;
    b.querySelectorAll(".sl-gh, .sl-upd").forEach((n) => {
      if (ro) ro.observe(n);
      const l = n.querySelector(".sl-l");
      if (l) new MutationObserver(() => holdWidth(n, reactive())).observe(l, { characterData: true, childList: true, subtree: true });
    });
  }

  function openFor(anchor, st) {
    close();
    // The backdrop goes in first so it paints behind the window.
    const bd = el("div", "sl-backdrop");
    if (isLightBg()) bd.classList.add("sl-light");
    bd.addEventListener("click", () => close());
    document.body.appendChild(bd);
    const b = el("div", "sl-bubble", bubbleHTML(st));
    b.setAttribute("role", "dialog");
    b.setAttribute("aria-modal", "true");
    b.setAttribute("aria-label", `ShipLog: ${(st.container && st.container.name) || ""}`);
    if (isLightBg()) b.classList.add("sl-light");
    document.body.appendChild(b);
    b._backdrop = bd;
    try { b._ro = window.ShipLogWindowSize.hold(b, localStorage, ResizeObserver); } catch (e) {}
    tintButtons(b);
    holdBubble(b);
    // CSS centres the window, so `anchor` goes unused.
    const x = b.querySelector(".sl-x");
    x.addEventListener("click", (e) => { e.stopPropagation(); close(); });
    x.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); close(); } });
    const updBtn = b.querySelector(".sl-upd");
    if (updBtn) updBtn.addEventListener("click", (e) => {
      e.preventDefault(); e.stopPropagation();
      const cname = st.container && st.container.name;
      if (silentUpdate) armSilentLogHide(cname);
      armUpdateCheck(cname);
      const ok = confirmUpdate ? runNativeUpdateWithConfirm(cname) : runNativeUpdateNoConfirm(cname);
      if (ok) close();
      else { updBtn.querySelector(".sl-l").textContent = T("updateGone"); updBtn.classList.add("sl-upd-off"); }
    });
    wireAuto(b, st);
    wireWithoutBackup(b, st);
    wireHint(b, st);
    open = b;
  }

  // The update-all button calls Unraid's own updateAll() and counts the same
  // containers it acts on. It shows only while an update is pending, and writes
  // only on change, so the MutationObserver does not feed on it.
  function pendingUpdateCount() {
    try {
      const list = window.docker;
      if (!Array.isArray(list)) return 0;
      return list.filter((d) => d && Number(d.update) === 1).length;
    } catch (e) { return 0; }
  }

  function nativeUpdateAllAvailable() {
    return typeof window.updateAll === "function" || !!document.getElementById("updateAll");
  }

  function fireNativeUpdateAll() {
    try {
      if (typeof window.updateAll === "function") { window.updateAll(); return true; }
      const inp = document.getElementById("updateAll");
      if (inp) { inp.click(); return true; }
    } catch (e) {}
    return false;
  }

  function injectUpdateAllButton() {
    try {
      const toggle = document.querySelector("div.ToggleViewMode");
      if (!toggle || !toggle.parentNode) return;

      let btn = document.querySelector(".sl-updall");
      if (!btn) {
        btn = el("a", "sl-updall", "");
        btn.href = "#";
        btn.title = T("updateAllHint");
        if (isLightBg()) btn.classList.add("sl-light");
        let timer = 0;
        const disarm = () => {
          clearTimeout(timer);
          if (!btn.classList.contains("sl-armed")) return;
          btn.classList.remove("sl-armed");
          delete btn.dataset.slN;
          injectUpdateAllButton();
        };
        btn.addEventListener("blur", disarm);
        btn.addEventListener("keydown", (e) => {
          if (e.key === "Escape") disarm();
        });
        btn.addEventListener("click", (e) => {
          e.preventDefault(); e.stopPropagation();
          const n = pendingUpdateCount();
          if (n === 0) return;
          // updateAll() has no confirmation of its own, so the button asks.
          if (confirmUpdate && !btn.classList.contains("sl-armed")) {
            btn.classList.add("sl-armed");
            btn.innerHTML = labelled(G.Sync, T("askAll").replace("%n", n));
            timer = setTimeout(disarm, ARMED_MS);
            return;
          }
          disarm();
          if (silentUpdate) armSilentLogHide(pendingUpdateNames());
          armUpdateCheck(pendingUpdateNames());
          fireNativeUpdateAll();
        });
        // .ToggleViewMode is a right-aligned flex row, so its first child sits
        // directly left of the toggle.
        toggle.insertBefore(btn, toggle.firstChild);
      }

      const n = nativeUpdateAllAvailable() ? pendingUpdateCount() : 0;
      if (btn.dataset.slN !== String(n) && !btn.classList.contains("sl-armed")) {
        btn.dataset.slN = String(n);
        btn.innerHTML = labelled(G.Sync, `${T("updateAll")} (${n})`);
      }
      const want = n >= 1 ? "" : "none";
      if (btn.style.display !== want) btn.style.display = want;
    } catch (e) {}
  }

  function tagRows() {
    let n = 0;
    for (const tr of findRows()) {
      const st = byName[norm(rowName(tr))];
      if (!st) continue;
      const cell = findUpdateCell(tr);
      if (!cell) continue;
      // A row Folder View re-renders keeps the mark but loses the chip, so the
      // mark only counts while the chip is still there.
      if (cell.getAttribute(MARK) && cell.querySelector(":scope > .sl-chiprow")) continue;
      const upd = isUpdate(st), seUpd = hasUpdate(st);
      let chip;
      // An unmaintained or demoted app gets a warning chip in place of the
      // changelog chip; it still opens the window with the reason.
      if (st.unmaintained) {
        chip = el("a", "sl-chip sl-unmaint", `${WARN_ICON}<span>${esc(T("unmaintained"))}</span>`);
        chip.title = `ShipLog: ${st.unmaintained_reason || T("unmaintained")}`;
      } else if (st.ca_deprecated) {
        chip = el("a", "sl-chip sl-dep", `${WARN_ICON}<span>${esc(T("deprecated"))}</span>`);
        chip.title = `ShipLog: ${st.ca_deprecated_note || T("deprecated")}`;
      } else {
        const nv = newerVersion(st);
        const rc = upd ? (seUpd ? riskClass(st) : "low") : (nv ? "info" : (noUpstream(st) ? "grey" : "ok"));
        const label = upd ? (seUpd ? kindLabel(st) : T("update")) : T("uptodate");
        chip = el("a", "sl-chip", `${LOG_ICON}<span>${esc(T("changelog"))}</span><span class="sl-amp sl-${rc}"></span>`);
        chip.title = nv ? `ShipLog: ${fillV(T("newerChipHint"), nv)}` : `ShipLog: ${label} · ${T("clickHint")}`;
      }
      chip.href = "#";
      chip.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); openFor(chip, st); });
      const row = el("div", "sl-chiprow");
      row.appendChild(chip);
      if (auEnabled && auIsExcluded(st.container && st.container.name)) row.appendChild(autoBadge(st));
      if (guardOf(st)) row.appendChild(guardBadge(st));
      if (vulnCount(st)) row.appendChild(vulnBadge(st));
      if (st.template_new) row.appendChild(templateBadge(st));
      cell.appendChild(row);
      cell.setAttribute(MARK, "1");
      n++;
    }
    return n;
  }

  document.addEventListener("click", (e) => {
    if (open && !open.contains(e.target) && !e.target.closest(".sl-chip")) close();
  });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); });

  // The confirm and silent preferences also apply to Unraid's own update links.
  // The capture phase acts before their onclick opens a dialog, and the match
  // covers update links only, so remove or stop dialogs stay untouched.
  document.addEventListener("click", (e) => {
    try {
      const a = e.target && e.target.closest ? e.target.closest("a[onclick], a.exec, [onclick]") : null;
      if (!a || a.closest(".sl-chip") || a.closest(".sl-chiprow") || a.closest(".sl-bubble")) return;
      const blob = norm(a.textContent) + " " + norm(a.getAttribute("onclick") || "");
      if (!/updatecontainer|apply update|aktualisierung anwenden|force update|update erzwingen|rebuild ready|installupdate/.test(blob)) return;
      if (silentUpdate) armSilentLogHide(anchorName(a));
      armUpdateCheck(anchorName(a));
      if (!confirmUpdate) {
        // Without openDocker the native handler runs with its confirm, since
        // clicking the same link again would loop.
        const name = anchorName(a);
        if (name && typeof window.openDocker === "function") {
          e.preventDefault(); e.stopPropagation();
          close(); // stopPropagation keeps the outside-click listener from closing it
          try { window.openDocker("update_container " + encodeURIComponent(name), T("updatingOne"), "", "loadlist"); }
          catch (err) {
            if (typeof window.updateContainer === "function") window.updateContainer(name);
            else clickNativeAnchor(name);
          }
        }
      }
    } catch (err) {}
  }, true);

  async function boot() {
    // The update-all button needs no engine.
    injectUpdateAllButton();
    // Unraid re-renders the table on its auto-refresh. An update streams its log
    // as hundreds of mutations a second, and a full rescan per mutation freezes
    // the tab, so mutations inside dialogs are ignored and bursts coalesce into a
    // leading and a trailing pass.
    let moT = null, moTrail = false;
    const moPass = () => {
      moTrail = false;
      tagRows(); injectUpdateAllButton(); refreshSpinners();
      moT = setTimeout(() => { moT = null; if (moTrail) moPass(); }, 60);
    };
    const mo = new MutationObserver((recs) => {
      let relevant = false;
      for (let i = 0; i < recs.length && !relevant; i++) {
        const t = recs[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest(".sweet-alert, .sweet-overlay, .sl-bubble, .sl-backdrop")) continue;
        relevant = true;
      }
      if (!relevant) return;
      if (moT) { moTrail = true; return; }
      moPass();
    });
    try { mo.observe(document.body, { childList: true, subtree: true }); } catch (e) {}

    const ok = await load();
    if (!ok) return;
    const n = tagRows();
    console.log(`${TAG} tagged ${n} container(s) with updates`);
  }
  boot();

  const DEMO_DATA = [
    { container: { name: "Immich", image: "ghcr.io/imagegenius/immich", tag: "v1.122.0" },
      newest_tag: "v1.124.2", kind: "minor", risk: "medium", risk_reason: "2 minor versions",
      changelog: { from_tag: "v1.122.0", to_tag: "v1.124.2", skipped_count: 2,
        raw: "## v1.124.2\n- fix: transcode leak\n## v1.124.0\n- breaking: requires PostgreSQL >= 15",
        source: "GitHub releases via OCI label", url: "https://github.com/immich-app/immich/releases" } },
  ];
})();
