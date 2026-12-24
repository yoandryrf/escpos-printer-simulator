'use strict';

const state = {
  printers: new Map(), jobs: new Map(), filter: '', conn: 'connecting', fresh: new Set(), newAbove: 0, unseen: 0,
  sections: new Map(), open: null, tab: 'receipt', width: 0, detail: null,
  query: '', found: null,
};
const MAX_JOBS = 200;
const STATE_FLAGS = ['online', 'cover_open', 'paper_near_end', 'paper_out', 'drawer_open'];
const FAILURES = { none: [], refuse: [], blackhole: [], hang: [], slow: [['bytes_per_sec', 200]], drop: [['after_bytes', 100]], delay: [['ms', 1000]] };
const SECTIONS = ['state', 'failure', 'connections'];
const NARROW = window.matchMedia('(max-width: 1099px)');
const REDUCED = window.matchMedia('(prefers-reduced-motion: reduce)');
const FRESH_MS = 10000;
const TOAST_MS = 5000;
const MAX_TOASTS = 3;
const DOWNLOAD_ICON = '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 3v9.5M6 8.5l4 4 4-4M3.5 13v3.5h13V13"/></svg>';

const $ = (sel, root = document) => root.querySelector(sel);
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

/** Calls the JSON API and returns the parsed body; throws with the server's error message on failure. */
async function api(method, path, body) {
  const res = await fetch(path, { method, headers: body ? { 'Content-Type': 'application/json' } : {}, body: body ? JSON.stringify(body) : undefined });
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) throw new Error((data && data.error) || `${res.status} ${res.statusText}`);
  return data;
}

/** Returns the paper width (mm) of a printer, 80 if unknown. */
const widthOf = (name) => (state.printers.get(name) || {}).width || 80;

/** Returns the paper width (mm) the detail panel draws job j at: the one picked there, else its printer's. */
const previewWidth = (j) => state.width || widthOf(j.printer);

/** Returns the URL of the receipt image of job j on paper of the given width (mm). */
const pngUrl = (j, width) => `/api/jobs/${encodeURIComponent(j.id)}/png?width=${width}`;

/**
 * Reads a value from localStorage, ignoring browsers that block storage.
 * @param {string} key storage key
 * @returns {string|null} the stored value, or null
 */
function load(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}

/**
 * Writes a value to localStorage, ignoring browsers that block storage.
 * @param {string} key storage key
 * @param {string} value value to store
 */
function save(key, value) {
  try { localStorage.setItem(key, value); } catch { /* storage blocked */ }
}

/**
 * Applies and remembers the colour theme. "auto" follows the operating system.
 * @param {'auto'|'light'|'dark'} choice the theme picked by the user
 */
function applyTheme(choice) {
  if (choice === 'light' || choice === 'dark') document.documentElement.dataset.theme = choice;
  else delete document.documentElement.dataset.theme;
  save('printersim.theme', choice);
  document.querySelectorAll('[data-theme-choice]').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.themeChoice === choice)));
}

/**
 * Says how a printer is doing, for its status dot and chip.
 * An active network failure wins (amber, red when the port is closed), then a closed port,
 * then hardware states that stop printing (red), then paper near end (amber).
 * @param {object} p printer info from the API
 * @returns {{level: 'ok'|'warn'|'bad', label: string|null}} level and translated reason
 */
function printerStatus(p) {
  const st = p.state || {};
  const mode = (p.failure && p.failure.mode) || 'none';
  if (mode !== 'none') return { level: p.listening ? 'warn' : 'bad', label: t('mode_' + mode) };
  if (!p.listening) return { level: 'bad', label: t('notListening') };
  if (st.error && st.error !== 'none') return { level: 'bad', label: `${t('errorLabel')}: ${t('err_' + st.error)}` };
  for (const flag of ['paper_out', 'cover_open']) if (st[flag]) return { level: 'bad', label: t(flag) };
  if (!st.online) return { level: 'bad', label: t('offline') };
  if (st.paper_near_end) return { level: 'warn', label: t('paper_near_end') };
  return { level: 'ok', label: null };
}

const leaving = new Map();

/**
 * Plays an element's "leaving" animation, then runs done. Runs done at once when the element is not
 * shown or has no animation (for example with reduced motion).
 * @param {HTMLElement} el panel or backdrop to hide
 * @param {function(): void} done hides the element for good
 */
function animateOut(el, done) {
  cancelLeave(el);
  if (el.hidden || getComputedStyle(el).display === 'none') { done(); return; }
  el.classList.add('leaving');
  if (getComputedStyle(el).animationName === 'none') { el.classList.remove('leaving'); done(); return; }
  const finish = () => { if (leaving.get(el) !== finish) return; cancelLeave(el); done(); };
  leaving.set(el, finish);
  el.addEventListener('animationend', finish, { once: true });
}

/**
 * Stops a leaving animation in progress, so a panel opened again stays open.
 * @param {HTMLElement} el panel or backdrop
 */
function cancelLeave(el) {
  const finish = leaving.get(el);
  if (finish) el.removeEventListener('animationend', finish);
  leaving.delete(el);
  el.classList.remove('leaving');
}

/**
 * Opens or closes the printers sidebar. On wide screens the choice is remembered.
 * @param {boolean} open true to show the sidebar
 */
function setSidebar(open) {
  const sidebar = $('#printers');
  animateLayout(() => {
    if (open) {
      cancelLeave(sidebar);
      document.body.classList.add('sidebar-open');
    } else {
      animateOut(sidebar, () => document.body.classList.remove('sidebar-open'));
    }
  });
  const toggle = $('#sidebar-toggle');
  toggle.setAttribute('aria-expanded', String(open));
  toggle.dataset.i18nAria = open ? 'hidePrinters' : 'showPrinters';
  toggle.setAttribute('aria-label', t(toggle.dataset.i18nAria));
  if (!NARROW.matches) save('printersim.sidebar', open ? 'open' : 'closed');
  syncBackdrop();
}

/** Shows the dimmed backdrop when, on a narrow screen, a panel covers the content. */
function syncBackdrop() {
  const backdrop = $('#backdrop');
  const sidebarShown = document.body.classList.contains('sidebar-open') && !$('#printers').classList.contains('leaving');
  const detailShown = !$('#detail').hidden && !$('#detail').classList.contains('leaving');
  if (NARROW.matches && (sidebarShown || detailShown)) {
    cancelLeave(backdrop);
    backdrop.hidden = false;
  } else {
    animateOut(backdrop, () => { backdrop.hidden = true; });
  }
}

/** Renders (or re-renders) the control card of printer p, keeping open sections and the focused field. */
function renderPrinter(p) {
  state.printers.set(p.name, p);
  let card = document.getElementById('printer-' + p.name);
  if (!card) {
    card = document.createElement('article');
    card.id = 'printer-' + p.name;
    card.className = 'printer';
    $('#printercards').append(card);
    $('#filter').append(new Option(p.name, p.name));
    card.addEventListener('toggle', () => {
      const open = new Set([...card.querySelectorAll('details[open]')].map((d) => d.dataset.section));
      state.sections.set(p.name, open);
    }, true);
  }
  const focus = rememberFocus(card);
  const open = state.sections.get(p.name) || new Set(['state']);
  const st = p.state || {};
  const f = p.failure || { mode: 'none' };
  const mode = f.mode || 'none';
  const status = printerStatus(p);
  const section = (key, title, body) => `<details data-section="${key}" ${open.has(key) ? 'open' : ''}><summary>${t(title)}</summary><div class="section">${body}</div></details>`;
  card.innerHTML = `
    <header class="printer-head">
      <span class="dot lvl-${status.level}" aria-hidden="true"></span>
      <h3 title="${esc(p.name)}">${esc(p.name)}</h3>
      ${status.label ? `<span class="pill lvl-${status.level}">${esc(status.label)}</span>` : ''}
    </header>
    <p class="addr mono">${esc(p.addr)} · ${p.width} mm · ${t('queue')} ${p.queue}</p>
    ${section('state', 'stateLegend', `
      ${STATE_FLAGS.map((k) => `<label class="field">${t(k)} <input type="checkbox" class="switch" data-state="${k}" ${st[k] ? 'checked' : ''}></label>`).join('')}
      <label class="field">${t('errorLabel')} <select data-state="error">${['none', 'recoverable', 'unrecoverable'].map((e) => `<option value="${e}" ${st.error === e ? 'selected' : ''}>${t('err_' + e)}</option>`).join('')}</select></label>`)}
    ${section('failure', 'failureLegend', `
      <label class="field">${t('mode')} <select data-failure>${Object.keys(FAILURES).map((m) => `<option value="${m}" ${m === mode ? 'selected' : ''}>${t('mode_' + m)}</option>`).join('')}</select></label>
      ${FAILURES[mode].map(([k, def]) => `<label class="field">${t(k)} <input type="number" min="1" data-param="${k}" value="${f[k] || def}"></label>`).join('')}
      ${p.firewall_hint ? `<div class="hint"><p>${t('blackholeHint')}</p><pre>${esc(p.firewall_hint)}</pre><button type="button" class="btn" data-copy>${t('copy')}</button></div>` : ''}`)}
    ${section('connections', 'connectionsLegend', `
      <label class="field">${t('whenBusy')} <select data-busy>${['queue', 'refuse'].map((b) => `<option value="${b}" ${p.busy_policy === b ? 'selected' : ''}>${t('busy_' + b)}</option>`).join('')}</select></label>
      <label class="field">${t('idleTimeout')} <input type="text" data-idle value="${p.idle_timeout_ms / 1000}s"></label>`)}
    <div class="printer-foot"><button type="button" class="btn" data-test>${t('printTest')}</button><button type="button" class="btn" data-file>${t('printFile')}</button><button type="button" class="btn" data-clear>${t('clearJobs')}</button><span class="err" role="status"></span></div>`;
  restoreFocus(card, focus);
  bindPrinter(card, p);
}

/**
 * Notes which control of a card has focus, and what was typed in it, before the card is redrawn.
 * @param {HTMLElement} card printer card
 * @returns {{selector: string, value: string, typing: boolean}|null} how to find the control again, or null
 */
function rememberFocus(card) {
  const el = document.activeElement;
  if (!el || !card.contains(el)) return null;
  for (const attr of ['data-state', 'data-param', 'data-failure', 'data-busy', 'data-idle', 'data-test', 'data-file', 'data-clear', 'data-copy']) {
    if (el.hasAttribute(attr)) {
      const v = el.getAttribute(attr);
      return { selector: v ? `[${attr}="${v}"]` : `[${attr}]`, value: el.value, typing: el.tagName === 'INPUT' && el.type !== 'checkbox' };
    }
  }
  return null;
}

/**
 * Puts focus (and any half-typed value) back on the control noted by rememberFocus.
 * @param {HTMLElement} card printer card
 * @param {{selector: string, value: string, typing: boolean}|null} focus noted control
 */
function restoreFocus(card, focus) {
  if (!focus) return;
  const el = $(focus.selector, card);
  if (!el) return;
  if (focus.typing) el.value = focus.value;
  el.focus();
}

/**
 * Prints the sample ticket on a printer and shows any error in err.
 * @param {string} name printer name
 * @param {HTMLElement} err element for the error message
 */
function printTest(name, err) {
  err.textContent = '';
  api('POST', '/api/printers/' + encodeURIComponent(name) + '/test-ticket').catch((e) => { err.textContent = e.message; });
}

/** Returns the printer that page-wide actions use: the filtered one, else the first. */
const mainPrinter = () => state.filter || state.printers.keys().next().value;

/**
 * Prints a file of raw ESC/POS data (such as a downloaded .bin) on a printer; errors show in its card.
 * @param {string} name printer name
 * @param {File} file file picked or dropped by the user
 */
async function printFile(name, file) {
  const show = (msg) => { const err = $('.err', document.getElementById('printer-' + name)); if (err) err.textContent = msg; };
  show('');
  try {
    const res = await fetch('/api/printers/' + encodeURIComponent(name) + '/print', { method: 'POST', body: file });
    if (!res.ok) throw new Error((await res.json()).error);
  } catch (e) {
    show(`${file.name}: ${e.message}`);
    setSidebar(true);
  }
}

/**
 * Opens the file dialog and prints the chosen file. The input lives outside the cards, which are redrawn at any time.
 * @param {string} name printer name
 */
function pickFile(name) {
  const input = $('#file');
  input.value = '';
  input.onchange = () => { if (input.files[0]) printFile(name, input.files[0]); };
  input.click();
}

/** Prints files dropped on the page: on the printer card under the pointer, else on the main printer. */
function initDrop() {
  const drop = $('#drop');
  const target = (e) => {
    const card = e.target.closest && e.target.closest('.printer');
    return card ? card.id.slice('printer-'.length) : mainPrinter();
  };
  const hasFiles = (e) => e.dataTransfer && [...e.dataTransfer.types].includes('Files');
  document.addEventListener('dragover', (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    $('span', drop).textContent = t('dropToPrint').replace('{p}', target(e));
    drop.hidden = false;
  });
  document.addEventListener('dragleave', (e) => { if (!e.relatedTarget) drop.hidden = true; });
  document.addEventListener('drop', (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    drop.hidden = true;
    const name = target(e);
    for (const file of e.dataTransfer.files) printFile(name, file);
  });
}

/** Wires the controls of a printer card to PATCH/DELETE calls. */
function bindPrinter(card, p) {
  const err = $('.err', card);
  const base = '/api/printers/' + encodeURIComponent(p.name);
  const fail = (e) => { err.textContent = e.message; };
  const patch = (body) => api('PATCH', base, body).then(renderPrinter).catch(fail);
  card.querySelectorAll('[data-state]').forEach((el) => el.addEventListener('change', () => {
    patch({ state: { [el.dataset.state]: el.type === 'checkbox' ? el.checked : el.value } });
  }));
  const sendFailure = () => {
    const mode = $('[data-failure]', card).value;
    const body = { mode };
    for (const [k, def] of FAILURES[mode]) {
      const input = $(`[data-param="${k}"]`, card);
      body[k] = input ? Number(input.value) : def;
    }
    patch({ failure: body });
  };
  $('[data-failure]', card).addEventListener('change', sendFailure);
  card.querySelectorAll('[data-param]').forEach((el) => el.addEventListener('change', sendFailure));
  $('[data-busy]', card).addEventListener('change', (e) => patch({ busy_policy: e.target.value }));
  $('[data-idle]', card).addEventListener('change', (e) => patch({ idle_timeout: e.target.value }));
  $('[data-test]', card).addEventListener('click', () => printTest(p.name, err));
  $('[data-file]', card).addEventListener('click', () => pickFile(p.name));
  $('[data-clear]', card).addEventListener('click', () => api('DELETE', base + '/jobs').catch(fail));
  const copy = $('[data-copy]', card);
  if (copy) copy.addEventListener('click', () => navigator.clipboard.writeText(p.firewall_hint));
}

/**
 * Returns the badges of a job: drawer kick / beep events and the warning count.
 * @param {object} j job from the API
 * @returns {string} HTML of the badges
 */
function jobBadges(j) {
  const events = (j.events || []).filter((e) => e.kind !== 'cut');
  const warnings = j.warnings || [];
  return events.map((e) => `<span class="badge badge-ev">${t(e.kind === 'drawer_kick' ? 'drawerKick' : 'beep')} ${esc(e.detail)}</span>`).join('')
    + (warnings.length ? `<span class="badge badge-warn">${warnings.length} ${t('warnings')}</span>` : '');
}

/**
 * Returns the drawn receipt as white paper. In the wall it is capped in height and shows "See full".
 * @param {object} j job from the API
 * @param {boolean} capped true for the wall card, false for the detail panel
 * @returns {string} HTML of the paper
 */
function paperView(j, capped) {
  const width = capped ? widthOf(j.printer) : previewWidth(j);
  return `<div class="paper w${width}"><div class="ticket">
    <img loading="lazy" alt="${esc(t('receipt'))} ${esc(j.id)}" src="${pngUrl(j, width)}">
    ${capped ? `<span class="more">${t('seeFull')} ↓</span>` : ''}</div></div>`;
}

/**
 * Marks a capped ticket as clipped when its image is taller than the box, so the fade and "See full" show.
 * @param {HTMLElement} ticket the .ticket element of a wall card
 */
function markClipped(ticket) {
  const img = $('img', ticket);
  if (img && img.complete && img.naturalWidth) ticket.classList.toggle('clipped', ticket.scrollHeight > ticket.clientHeight + 1);
}

const ROW = 4;
const CARD_GAP = 16;

/**
 * Makes a wall card span as many 4px grid rows as its real height (plus the gap), for the masonry layout.
 * @param {HTMLElement} card job card in the wall
 */
function placeCard(card) {
  card.style.gridRowEnd = rowSpan(card);
}

/**
 * Returns the grid-row-end value a card needs for its current height (offsetHeight ignores running animations).
 * @param {HTMLElement} card job card in the wall
 * @returns {string} e.g. "span 52"
 */
function rowSpan(card) {
  return `span ${Math.max(1, Math.ceil((card.offsetHeight + CARD_GAP) / ROW))}`;
}

/**
 * Returns where each shown card is on screen (running animations included). Screen coordinates, because the
 * wall itself moves when the sidebar opens or closes.
 * @returns {Map<HTMLElement, {x: number, y: number}>}
 */
function cardBoxes() {
  const boxes = new Map();
  for (const card of $('#joblist').children) {
    if (card.hidden) continue;
    const r = card.getBoundingClientRect();
    boxes.set(card, { x: r.left, y: r.top });
  }
  return boxes;
}

/**
 * Runs a change that moves wall cards, then slides each card from where it was to its new place;
 * cards that just appeared fade in. Without motion (reduced-motion setting) it only runs the change.
 * @param {function(): void} change the DOM change (open a panel, filter, add or remove cards)
 */
function animateLayout(change) {
  if (REDUCED.matches) {
    change();
    $('#joblist').querySelectorAll('.job').forEach(placeCard);
    return;
  }
  const before = cardBoxes();
  change();
  const cards = [...$('#joblist').children].filter((c) => !c.hidden);
  cards.forEach((c) => c.getAnimations().forEach((a) => { if (a.id === 'move') a.cancel(); }));
  cards.forEach(placeCard);
  for (const [card, now] of cardBoxes()) {
    const was = before.get(card);
    if (!was) {
      card.animate([{ opacity: 0, transform: 'scale(.97)' }, { opacity: 1, transform: 'none' }], { id: 'move', duration: 260, easing: 'ease-out' });
      continue;
    }
    const dx = was.x - now.x;
    const dy = was.y - now.y;
    if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue;
    card.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { id: 'move', duration: 320, easing: 'cubic-bezier(.2, .8, .2, 1)' });
  }
}

/** Re-checks "See full" when a card or its image changes size, and re-places the card (animated) when its height changed. */
const clipWatcher = new ResizeObserver((entries) => entries.forEach((e) => {
  const card = e.target.closest('.job');
  if (!card) return;
  const ticket = $('.ticket', card);
  if (ticket) markClipped(ticket);
  if (!card.hidden && card.style.gridRowEnd !== rowSpan(card)) animateLayout(() => placeCard(card));
}));

/** Tells whether the wall shows job j with the current printer filter and search. */
const isShown = (j) => (!state.filter || state.filter === j.printer) && (!state.found || state.found.has(j.id));

/** Applies the printer filter and the search to every card, and says so when nothing matches. */
function applyFilters() {
  let shown = 0;
  for (const card of $('#joblist').children) {
    card.hidden = !isShown(state.jobs.get(card.id.slice(4)));
    if (!card.hidden) shown++;
  }
  const none = $('#no-results');
  none.hidden = !state.found || shown > 0;
  none.textContent = t('noResults').replace('{q}', state.query);
}

/** Runs the search in the box on the server, which also knows tickets the wall no longer holds. */
async function runSearch() {
  const q = $('#search').value.trim();
  state.query = q;
  const jobs = q ? await api('GET', '/api/jobs?q=' + encodeURIComponent(q)) : null;
  if (state.query !== q) return; // a newer search is running
  state.found = jobs && new Set(jobs.map((j) => j.id));
  animateLayout(() => {
    (jobs || []).filter((j) => !state.jobs.has(j.id)).forEach(upsertJob);
    trimJobs();
    applyFilters();
  });
}

let searchTimer = 0;

/** Runs the search shortly after the last call, so typing does not send one per key. */
function searchSoon() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => runSearch().catch((e) => { $('#no-results').hidden = false; $('#no-results').textContent = e.message; }), 250);
}

/** Adds or updates a job card, newest on top. Refreshes the detail panel when it shows this job. */
function upsertJob(j) {
  state.jobs.set(j.id, j);
  let card = document.getElementById('job-' + j.id);
  if (!card) {
    card = document.createElement('article');
    card.id = 'job-' + j.id;
    card.className = 'job';
    card.tabIndex = 0;
    card.setAttribute('role', 'button');
    card.addEventListener('click', () => openDetail(j.id));
    card.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openDetail(j.id); }
    });
    const older = [...$('#joblist').children].find((c) => state.jobs.get(c.id.slice(4))?.started_at <= j.started_at);
    $('#joblist').insertBefore(card, older || null);
    clipWatcher.observe(card);
  }
  card.dataset.printer = j.printer;
  card.hidden = !isShown(j);
  card.classList.toggle('fresh', state.fresh.has(j.id));
  card.setAttribute('aria-current', String(state.open === j.id));
  card.setAttribute('aria-label', `${j.printer} ${t('st_' + j.status)} ${new Date(j.started_at).toLocaleTimeString()}`);
  const done = j.status !== 'receiving';
  card.querySelectorAll('img').forEach((img) => clipWatcher.unobserve(img));
  card.innerHTML = `
    <header class="job-head">
      <b>${esc(j.printer)}</b>
      ${state.fresh.has(j.id) ? `<span class="badge new">${esc(t('newBadge'))}</span>` : ''}
      <span class="badge st-${esc(j.status)}">${esc(t('st_' + j.status))}</span>
      <time datetime="${esc(j.started_at)}">${new Date(j.started_at).toLocaleTimeString()}</time>
    </header>
    <div class="badges">${jobBadges(j)}</div>
    ${done ? paperView(j, true) : `<div class="receiving-box">${t('receiving')}</div>`}
    <footer class="job-foot">${j.bytes} B · ${j.duration_ms} ms · ${esc(j.end_reason ? t('end_' + j.end_reason) : '…')}</footer>`;
  const ticket = $('.ticket', card);
  if (ticket) {
    const img = $('img', ticket);
    img.addEventListener('load', () => markClipped(ticket));
    clipWatcher.observe(img);
    markClipped(ticket);
  }
  placeCard(card);
  if (state.open === j.id) renderDetail();
  trimJobs();
  $('#empty').hidden = state.jobs.size > 0;
}

/**
 * Opens the detail panel for a job and highlights its card.
 * @param {string} id job id
 */
function openDetail(id) {
  const prev = state.open && document.getElementById('job-' + state.open);
  if (prev) prev.setAttribute('aria-current', 'false');
  state.open = id;
  state.tab = 'receipt';
  state.width = 0;
  clearFresh(id);
  state.detail = null;
  const card = document.getElementById('job-' + id);
  if (card) card.setAttribute('aria-current', 'true');
  cancelLeave($('#detail'));
  $('#detail').hidden = false;
  document.body.classList.add('detail-open');
  if (NARROW.matches) setSidebar(false);
  renderDetail();
  syncBackdrop();
  $('#detail [data-close]').focus({ preventScroll: true });
}

/** Closes the detail panel and gives focus back to the job card it showed. */
function closeDetail() {
  if (!state.open) return;
  const card = document.getElementById('job-' + state.open);
  state.open = null;
  state.detail = null;
  const panel = $('#detail');
  animateOut(panel, () => {
    panel.hidden = true;
    panel.innerHTML = '';
    document.body.classList.remove('detail-open');
  });
  syncBackdrop();
  if (card) {
    card.setAttribute('aria-current', 'false');
    card.focus();
  }
}

/** Draws the detail panel for state.open: header, data, badges, tabs, paper width, warnings and downloads. */
function renderDetail() {
  const j = state.jobs.get(state.open);
  const panel = $('#detail');
  if (!j) return;
  const id = encodeURIComponent(j.id);
  const done = j.status !== 'receiving';
  const tab = (key) => `<button type="button" role="tab" data-tab="${key}" aria-selected="${state.tab === key}">${t(key)}</button>`;
  panel.innerHTML = `
    <header class="detail-head">
      <div class="detail-title">
        <h2>${esc(j.printer)}</h2>
        <span class="badge st-${esc(j.status)}">${esc(t('st_' + j.status))}</span>
        <time datetime="${esc(j.started_at)}">${new Date(j.started_at).toLocaleString()}</time>
      </div>
      <button type="button" class="icon-btn" data-close aria-label="${esc(t('close'))}">✕</button>
    </header>
    <dl class="meta-grid">
      <div><dt>${t('client')}</dt><dd>${esc(j.client)}</dd></div>
      <div><dt>${t('bytes')}</dt><dd>${j.bytes} B</dd></div>
      <div><dt>${t('duration')}</dt><dd>${j.duration_ms} ms</dd></div>
      <div><dt>${t('endReason')}</dt><dd>${esc(j.end_reason ? t('end_' + j.end_reason) : '…')}</dd></div>
    </dl>
    <div class="badges">${jobBadges(j)}</div>
    ${done ? `
      <div class="tabs" role="tablist">${tab('receipt')}${tab('commands')}${tab('text')}</div>
      <div class="preview-width">
        <span id="preview-width">${t('previewWidth')}</span>
        <div class="seg" role="group" aria-labelledby="preview-width">${[58, 80].map((w) => `<button type="button" data-width="${w}" aria-pressed="${w === previewWidth(j)}">${w} mm</button>`).join('')}</div>
      </div>
      <div class="tab-panel" role="tabpanel"></div>
      <div data-warnings>${warningsView(j.warnings || [])}</div>
      <div class="downloads">
        <a class="btn" href="/api/jobs/${id}/raw" download="${esc(j.id)}.bin">${DOWNLOAD_ICON}.bin</a>
        <a class="btn" data-png href="${pngUrl(j, previewWidth(j))}" download="${esc(j.id)}.png">${DOWNLOAD_ICON}.png</a>
      </div>
      <div class="reprint">
        <button type="button" class="btn" data-reprint>${t('reprint')}</button>
        <select aria-label="${esc(t('reprintOn'))}">${[...state.printers.values()].map((p) => `<option value="${esc(p.name)}" ${p.name === j.printer ? 'selected' : ''}>${esc(p.name)} · ${p.width} mm</option>`).join('')}</select>
        <span class="err" role="status"></span>
      </div>` : `<div class="receiving-box">${t('receiving')}</div>`}`;
  $('[data-close]', panel).addEventListener('click', closeDetail);
  if (done) {
    $('[data-reprint]', panel).addEventListener('click', () => {
      const err = $('.reprint .err', panel);
      err.textContent = '';
      api('POST', `/api/jobs/${id}/print?printer=${encodeURIComponent($('.reprint select', panel).value)}`).catch((e) => { err.textContent = e.message; });
    });
  }
  panel.querySelectorAll('[data-tab]').forEach((btn) => btn.addEventListener('click', () => { state.tab = btn.dataset.tab; showTab(j); }));
  panel.querySelectorAll('[data-width]').forEach((btn) => btn.addEventListener('click', () => { state.width = Number(btn.dataset.width); showWidth(j); }));
  if (done) {
    showTab(j);
    showRenderWarnings(j);
  }
}

/** Redraws what depends on the paper width in the detail panel of job j: tab content, warnings and .png link. */
function showWidth(j) {
  const panel = $('#detail');
  panel.querySelectorAll('[data-width]').forEach((b) => b.setAttribute('aria-pressed', String(Number(b.dataset.width) === previewWidth(j))));
  $('[data-png]', panel).href = pngUrl(j, previewWidth(j));
  showTab(j);
  showRenderWarnings(j);
}

/** Returns the collapsible list of warnings, or nothing if there are none. It lists at most 100. */
function warningsView(warnings) {
  if (!warnings.length) return '';
  const more = warnings.length > 100 ? '<li>…</li>' : '';
  return `<details class="warnings"><summary>${t('warningsTitle')} (${warnings.length})</summary><ul>${warnings.slice(0, 100).map((w) => `<li>${esc(w)}</li>`).join('')}${more}</ul></details>`;
}

/**
 * Loads the decoded job once per paper width while its detail panel is open.
 * @param {object} j job shown in the panel
 * @returns {Promise<object>} the job with its ops, text and render warnings
 */
function loadDetail(j) {
  const width = previewWidth(j);
  if (!state.detail || state.detail.id !== j.id || state.detail.width !== width) {
    const data = api('GET', `/api/jobs/${encodeURIComponent(j.id)}?width=${width}`);
    const detail = { id: j.id, width, data };
    state.detail = detail;
    data.catch(() => { if (state.detail === detail) state.detail = null; }); // the next try asks again
  }
  return state.detail.data;
}

/** Adds to the detail panel of job j what did not fit on the paper, which is only known by drawing the ticket. */
async function showRenderWarnings(j) {
  const width = previewWidth(j);
  try {
    const found = (await loadDetail(j)).render_warnings || [];
    const box = $('#detail [data-warnings]');
    if (box && state.open === j.id && previewWidth(j) === width) box.innerHTML = warningsView([...(j.warnings || []), ...found]);
  } catch { /* the Commands and Text tabs show the error */ }
}

/**
 * Fills the detail panel's tab content; Commands and Text load once from the API.
 * @param {object} j job shown in the panel
 */
async function showTab(j) {
  const panel = $('#detail');
  panel.querySelectorAll('[data-tab]').forEach((b) => b.setAttribute('aria-selected', String(b.dataset.tab === state.tab)));
  const box = $('.tab-panel', panel);
  if (!box) return;
  if (state.tab === 'receipt') {
    box.innerHTML = paperView(j, false);
    return;
  }
  const tabNow = state.tab;
  const width = previewWidth(j);
  const stale = () => state.open !== j.id || state.tab !== tabNow || previewWidth(j) !== width;
  try {
    const d = await loadDetail(j);
    if (stale()) return;
    box.innerHTML = tabNow === 'text' ? `<pre class="text">${esc(d.text)}</pre>` : commandsView(d);
  } catch (e) {
    if (!stale()) box.textContent = e.message;
  }
}

/** Returns the decoded command table next to a hex dump of the raw bytes. */
function commandsView(d) {
  const rows = d.ops.map((op) => `<tr class="${op.warning ? 'warn' : ''}"><td>${op.offset}</td><td><code>${esc(op.hex)}</code></td>
    <td>${esc(op.name)}${op.text ? ` <q>${esc(op.text)}</q>` : ''}${op.warning ? `<br><small>${esc(op.warning)}</small>` : ''}</td></tr>`).join('');
  return `<div class="cmds"><table><thead><tr><th>${t('offset')}</th><th>${t('hex')}</th><th>${t('command')}</th></tr></thead><tbody>${rows}</tbody></table>
    <pre class="hex">${esc(hexDump(d.raw_base64))}</pre></div>`;
}

/** Formats base64 data as offset / 16 hex bytes / ASCII lines. */
function hexDump(b64) {
  const bin = atob(b64);
  const lines = [];
  for (let i = 0; i < bin.length; i += 16) {
    const chunk = [...bin.slice(i, i + 16)];
    const hex = chunk.map((c) => c.charCodeAt(0).toString(16).padStart(2, '0')).join(' ');
    const ascii = chunk.map((c) => { const n = c.charCodeAt(0); return n >= 32 && n < 127 ? c : '.'; }).join('');
    lines.push(`${i.toString(16).padStart(6, '0')}  ${hex.padEnd(47)}  ${ascii}`);
  }
  return lines.join('\n');
}

/** Keeps at most MAX_JOBS cards (more while a search shows old ones), dropping the oldest; closes the detail panel if its job goes. */
function trimJobs() {
  if (state.found) return;
  const cards = $('#joblist').children;
  while (cards.length > MAX_JOBS) {
    const last = cards[cards.length - 1];
    const id = last.id.slice(4);
    if (state.open === id) closeDetail();
    state.jobs.delete(id);
    last.remove();
  }
}

/** Removes all job cards of one printer; closes the detail panel if it showed one of them. */
function removeJobsOf(printer) {
  for (const [id, j] of state.jobs) {
    if (j.printer === printer) {
      if (state.open === id) closeDetail();
      state.jobs.delete(id);
      document.getElementById('job-' + id)?.remove();
    }
  }
  $('#empty').hidden = state.jobs.size > 0;
}

/** Shows the live-stream status pill: connecting, live or reconnecting. */
function setConn(status) {
  state.conn = status;
  const conn = $('#conn');
  conn.textContent = t(status);
  conn.className = 'pill' + (status === 'live' ? ' lvl-ok' : status === 'reconnecting' ? ' lvl-bad' : '');
}

/** Re-renders every text in the page after a language change. */
function retranslate() {
  setConn(state.conn);
  setSidebar(document.body.classList.contains('sidebar-open'));
  state.printers.forEach(renderPrinter);
  [...state.jobs.values()].forEach(upsertJob);
  applyFilters();
  renderNewPill();
}

/** Wires the top bar (sidebar, language, theme, help), the panels' close actions and the Esc key. */
function initChrome() {
  applyStaticTexts();
  setConn(state.conn);
  applyTheme(load('printersim.theme') || 'auto');
  document.querySelectorAll('[data-theme-choice]').forEach((b) => b.addEventListener('click', () => applyTheme(b.dataset.themeChoice)));
  setSidebar(!NARROW.matches && load('printersim.sidebar') !== 'closed');
  $('#sidebar-toggle').addEventListener('click', () => setSidebar(!document.body.classList.contains('sidebar-open')));
  $('#sidebar-close').addEventListener('click', () => setSidebar(false));
  $('#backdrop').addEventListener('click', () => { closeDetail(); setSidebar(false); });
  NARROW.addEventListener('change', () => setSidebar(!NARROW.matches && load('printersim.sidebar') !== 'closed'));
  initLangMenu();
  const help = $('#help');
  $('#empty-test').addEventListener('click', () => {
    const name = mainPrinter();
    if (name) printTest(name, $('#empty-err'));
  });
  $('#help-open').addEventListener('click', () => help.showModal());
  $('#help-close').addEventListener('click', () => help.close());
  help.addEventListener('click', (e) => { if (e.target === help) help.close(); });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || help.open) return;
    if (!$('#lang-list').hidden) { setLangMenu(false); $('#lang').focus(); return; }
    if (state.open) closeDetail();
    else if (NARROW.matches && document.body.classList.contains('sidebar-open')) setSidebar(false);
  });
}

/* Flags drawn as SVG: emoji flags show as plain letters on Windows. */
const FLAGS = {
  es: '<svg class="flag" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#c60b1e"/><rect y="3.5" width="20" height="7" fill="#ffc400"/></svg>',
  en: '<svg class="flag" viewBox="0 0 20 14" aria-hidden="true"><rect width="20" height="14" fill="#fff"/>'
    + [0, 2, 4, 6, 8, 10, 12].map((i) => `<rect y="${(i * 14 / 13).toFixed(2)}" width="20" height="1.08" fill="#b22234"/>`).join('')
    + '<rect width="8" height="7.54" fill="#3c3b6e"/></svg>',
};
const LANG_NAMES = { es: 'Español', en: 'English' };

/**
 * Shows or hides the language list.
 * @param {boolean} open true to show the list
 */
function setLangMenu(open) {
  $('#lang-list').hidden = !open;
  $('#lang').setAttribute('aria-expanded', String(open));
}

/** Draws the language button and list for the current language. */
function renderLangMenu() {
  $('#lang').innerHTML = `${FLAGS[lang]}<span>${lang.toUpperCase()}</span><span class="chev" aria-hidden="true"></span>`;
  document.querySelectorAll('#lang-list [data-lang]').forEach((b) => {
    const code = b.dataset.lang;
    b.innerHTML = `${FLAGS[code]}<span>${LANG_NAMES[code]}</span>`;
    b.setAttribute('aria-checked', String(code === lang));
  });
}

/** Wires the language menu: open/close, pick a language, close on outside click. */
function initLangMenu() {
  renderLangMenu();
  $('#lang').addEventListener('click', () => {
    const open = $('#lang-list').hidden;
    setLangMenu(open);
    if (open) $('#lang-list [aria-checked="true"]').focus();
  });
  $('#lang-list').addEventListener('click', (e) => {
    const item = e.target.closest('[data-lang]');
    if (!item) return;
    setLangMenu(false);
    $('#lang').focus();
    if (item.dataset.lang === lang) return;
    setLang(item.dataset.lang);
    renderLangMenu();
    retranslate();
  });
  $('#lang-list').addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const items = [...document.querySelectorAll('#lang-list [data-lang]')];
    const i = items.indexOf(document.activeElement);
    items[(i + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length].focus();
  });
  document.addEventListener('click', (e) => {
    if (!e.target.closest('.lang-menu')) setLangMenu(false);
  });
}

/**
 * Tells the user a ticket arrived: highlights its card for a while, shows a toast, counts it on the
 * "new tickets" button when the wall is scrolled down, and in the tab title when the tab is in the background.
 * @param {object} j the job that just started
 */
function announceJob(j) {
  setTimeout(() => clearFresh(j.id), FRESH_MS);
  showToast(j);
  const card = document.getElementById('job-' + j.id);
  if (card && !card.hidden && $('#wall').scrollTop > 40) {
    state.newAbove++;
    renderNewPill();
  }
  if (document.hidden) {
    state.unseen++;
    document.title = `(${state.unseen}) PrinterSim`;
  }
}

/**
 * Removes the "new" highlight and badge from a job card.
 * @param {string} id job id
 */
function clearFresh(id) {
  if (!state.fresh.delete(id)) return;
  const card = document.getElementById('job-' + id);
  if (!card) return;
  card.classList.remove('fresh');
  $('.badge.new', card)?.remove();
}

/**
 * Shows a short toast for a new ticket; its "View" button opens the ticket. Keeps at most MAX_TOASTS.
 * @param {object} j the job that just started
 */
function showToast(j) {
  const box = $('#toasts');
  const toast = document.createElement('div');
  toast.className = 'toast';
  toast.innerHTML = `<span class="toast-dot" aria-hidden="true"></span>
    <span>${esc(t('newTicketOn').replace('{p}', j.printer))}</span>
    <button type="button">${esc(t('view'))}</button>`;
  const close = () => animateOut(toast, () => toast.remove());
  $('button', toast).addEventListener('click', () => {
    close();
    const card = document.getElementById('job-' + j.id);
    if (card) card.scrollIntoView({ block: 'nearest', behavior: REDUCED.matches ? 'auto' : 'smooth' });
    if (state.jobs.has(j.id)) openDetail(j.id);
  });
  box.append(toast);
  while (box.children.length > MAX_TOASTS) box.firstElementChild.remove();
  setTimeout(close, TOAST_MS);
}

/** Shows or hides the "↑ N new tickets" button at the top of the wall. */
function renderNewPill() {
  const pill = $('#new-pill');
  pill.hidden = state.newAbove === 0;
  pill.textContent = '↑ ' + (state.newAbove === 1 ? t('newTicketOne') : t('newTickets').replace('{n}', state.newAbove));
}

/** Wires the new-ticket alerts: the "new tickets" button, wall scroll, and the tab title counter. */
function initNewJobAlerts() {
  const wall = $('#wall');
  $('#new-pill').addEventListener('click', () => wall.scrollTo({ top: 0, behavior: REDUCED.matches ? 'auto' : 'smooth' }));
  wall.addEventListener('scroll', () => {
    if (wall.scrollTop > 40 || state.newAbove === 0) return;
    state.newAbove = 0;
    renderNewPill();
  }, { passive: true });
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) return;
    state.unseen = 0;
    document.title = 'PrinterSim';
  });
}

/** Opens the SSE stream; EventSource reconnects by itself. */
function connect() {
  const es = new EventSource('/api/events');
  es.onopen = () => setConn('live');
  es.onerror = () => setConn('reconnecting');
  es.addEventListener('printer.updated', (e) => renderPrinter(JSON.parse(e.data)));
  es.addEventListener('job.started', (e) => {
    const j = JSON.parse(e.data);
    const isNew = !state.jobs.has(j.id);
    if (isNew) state.fresh.add(j.id);
    animateLayout(() => upsertJob(j));
    if (isNew) announceJob(j);
  });
  for (const type of ['job.finished', 'job.updated']) {
    es.addEventListener(type, (e) => {
      animateLayout(() => upsertJob(JSON.parse(e.data)));
      if (state.query) searchSoon();
    });
  }
  es.addEventListener('job.deleted', (e) => animateLayout(() => {
    removeJobsOf(JSON.parse(e.data).printer);
    applyFilters();
  }));
}

/** Loads printers and recent jobs, then starts the live stream. */
async function init() {
  initChrome();
  $('#filter').addEventListener('change', (e) => {
    state.filter = e.target.value;
    animateLayout(applyFilters);
  });
  $('#search').addEventListener('input', searchSoon);
  initNewJobAlerts();
  initDrop();
  connect();
  const printers = await api('GET', '/api/printers');
  printers.forEach(renderPrinter);
  const lists = await Promise.all(printers.map((p) => api('GET', `/api/printers/${encodeURIComponent(p.name)}/jobs?limit=50`)));
  lists.flat().sort((a, b) => (a.started_at < b.started_at ? -1 : 1)).forEach(upsertJob);
}

init().catch((e) => { $('#conn').textContent = t('error') + ': ' + e.message; });
