'use strict';

const state = { printers: new Map(), jobs: new Map(), filter: '', conn: 'connecting' };
const MAX_JOBS = 200;
const STATE_FLAGS = ['online', 'cover_open', 'paper_near_end', 'paper_out', 'drawer_open'];
const FAILURES = { none: [], refuse: [], blackhole: [], hang: [], slow: [['bytes_per_sec', 200]], drop: [['after_bytes', 100]], delay: [['ms', 1000]] };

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

/** Renders (or re-renders) the control card of printer p. */
function renderPrinter(p) {
  state.printers.set(p.name, p);
  let card = document.getElementById('printer-' + p.name);
  if (!card) {
    card = document.createElement('article');
    card.id = 'printer-' + p.name;
    card.className = 'printer';
    $('#printers').append(card);
    $('#filter').append(new Option(p.name, p.name));
  }
  const st = p.state || {};
  const f = p.failure || { mode: 'none' };
  const mode = f.mode || 'none';
  card.innerHTML = `
    <header><h2>${esc(p.name)}</h2><span class="pill ${p.listening ? 'ok' : 'bad'}">${t(p.listening ? 'listening' : 'notListening')}</span></header>
    <p class="meta">${esc(p.addr)} · ${p.width} mm · ${t('queue')} ${p.queue}</p>
    <fieldset><legend>${t('stateLegend')}</legend>
      ${STATE_FLAGS.map((k) => `<label><input type="checkbox" data-state="${k}" ${st[k] ? 'checked' : ''}> ${t(k)}</label>`).join('')}
      <label>${t('errorLabel')} <select data-state="error">${['none', 'recoverable', 'unrecoverable'].map((e) => `<option value="${e}" ${st.error === e ? 'selected' : ''}>${t('err_' + e)}</option>`).join('')}</select></label>
    </fieldset>
    <fieldset><legend>${t('failureLegend')}</legend>
      <label>${t('mode')} <select data-failure>${Object.keys(FAILURES).map((m) => `<option value="${m}" ${m === mode ? 'selected' : ''}>${t('mode_' + m)}</option>`).join('')}</select></label>
      ${FAILURES[mode].map(([k, def]) => `<label>${t(k)} <input type="number" min="1" data-param="${k}" value="${f[k] || def}"></label>`).join('')}
      ${p.firewall_hint ? `<div class="hint"><p>${t('blackholeHint')}</p><pre>${esc(p.firewall_hint)}</pre><button type="button" data-copy>${t('copy')}</button></div>` : ''}
    </fieldset>
    <fieldset><legend>${t('connectionsLegend')}</legend>
      <label>${t('whenBusy')} <select data-busy>${['queue', 'refuse'].map((b) => `<option value="${b}" ${p.busy_policy === b ? 'selected' : ''}>${t('busy_' + b)}</option>`).join('')}</select></label>
      <label>${t('idleTimeout')} <input type="text" size="6" data-idle value="${p.idle_timeout_ms / 1000}s"></label>
    </fieldset>
    <div class="row"><button type="button" data-clear>${t('clearJobs')}</button><span class="err" role="status"></span></div>`;
  bindPrinter(card, p);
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
  $('[data-clear]', card).addEventListener('click', () => api('DELETE', base + '/jobs').catch(fail));
  const copy = $('[data-copy]', card);
  if (copy) copy.addEventListener('click', () => navigator.clipboard.writeText(p.firewall_hint));
}

/** Adds or updates a job card; new jobs go on top. */
function upsertJob(j) {
  state.jobs.set(j.id, j);
  let card = document.getElementById('job-' + j.id);
  if (!card) {
    card = document.createElement('article');
    card.id = 'job-' + j.id;
    card.className = 'job';
    $('#joblist').prepend(card);
  }
  card.dataset.printer = j.printer;
  card.hidden = !!state.filter && state.filter !== j.printer;
  const id = encodeURIComponent(j.id);
  const warnings = j.warnings || [];
  const events = (j.events || []).filter((e) => e.kind !== 'cut');
  const done = j.status !== 'receiving';
  card.innerHTML = `
    <header>
      <strong>${esc(j.printer)}</strong>
      <span class="pill st-${esc(j.status)}">${esc(t('st_' + j.status))}</span>
      ${events.map((e) => `<span class="pill ev">${t(e.kind === 'drawer_kick' ? 'drawerKick' : 'beep')} ${esc(e.detail)}</span>`).join('')}
      ${warnings.length ? `<span class="pill warn">${warnings.length} ${t('warnings')}</span>` : ''}
    </header>
    <p class="meta">${new Date(j.started_at).toLocaleString()} · ${esc(j.client)} · ${j.bytes} B · ${j.duration_ms} ms · ${esc(j.end_reason ? t('end_' + j.end_reason) : '…')}</p>
    ${done ? `
      <div class="tabs" role="tablist">
        <button type="button" role="tab" data-tab="receipt" aria-selected="true">${t('receipt')}</button>
        <button type="button" role="tab" data-tab="commands" aria-selected="false">${t('commands')}</button>
        <button type="button" role="tab" data-tab="text" aria-selected="false">${t('text')}</button>
        <a href="/api/jobs/${id}/raw" download="${esc(j.id)}.bin">.bin</a>
        <a href="/api/jobs/${id}/png" download="${esc(j.id)}.png">.png</a>
      </div>
      <div class="panel" data-panel="receipt"><img class="paper w${widthOf(j.printer)}" loading="lazy" alt="Receipt ${esc(j.id)}" src="/api/jobs/${id}/png"></div>
      <div class="panel" data-panel="commands" hidden></div>
      <div class="panel" data-panel="text" hidden></div>
      ${warnings.length ? `<details><summary>${t('warningsTitle')}</summary><ul>${warnings.map((w) => `<li>${esc(w)}</li>`).join('')}</ul></details>` : ''}`
      : `<p class="receiving">${t('receiving')}</p>`}`;
  if (done) bindJob(card, j);
  trimJobs();
  $('#empty').hidden = state.jobs.size > 0;
}

/** Wires a job card's tabs; command and text views load lazily from the API. */
function bindJob(card, j) {
  let detail = null;
  card.querySelectorAll('[data-tab]').forEach((btn) => btn.addEventListener('click', async () => {
    card.querySelectorAll('[data-tab]').forEach((b) => b.setAttribute('aria-selected', String(b === btn)));
    card.querySelectorAll('[data-panel]').forEach((panel) => { panel.hidden = panel.dataset.panel !== btn.dataset.tab; });
    const panel = $(`[data-panel="${btn.dataset.tab}"]`, card);
    if (btn.dataset.tab === 'receipt' || panel.dataset.loaded) return;
    try {
      detail = detail || await api('GET', '/api/jobs/' + encodeURIComponent(j.id));
      panel.innerHTML = btn.dataset.tab === 'text' ? `<pre class="text">${esc(detail.text)}</pre>` : commandsView(detail);
      panel.dataset.loaded = '1';
    } catch (e) {
      panel.textContent = e.message;
    }
  }));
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

/** Keeps at most MAX_JOBS cards, dropping the oldest. */
function trimJobs() {
  const cards = $('#joblist').children;
  while (cards.length > MAX_JOBS) {
    const last = cards[cards.length - 1];
    state.jobs.delete(last.id.slice(4));
    last.remove();
  }
}

/** Removes all job cards of one printer. */
function removeJobsOf(printer) {
  for (const [id, j] of state.jobs) {
    if (j.printer === printer) {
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
  conn.className = 'pill' + (status === 'live' ? ' ok' : status === 'reconnecting' ? ' bad' : '');
}

/** Re-renders every text in the page after a language change. */
function retranslate() {
  setConn(state.conn);
  state.printers.forEach(renderPrinter);
  [...state.jobs.values()].forEach(upsertJob);
}

/** Wires the language selector and the help dialog. */
function initChrome() {
  applyStaticTexts();
  setConn(state.conn);
  const select = $('#lang');
  select.value = lang;
  select.addEventListener('change', () => { setLang(select.value); retranslate(); });
  const help = $('#help');
  $('#help-open').addEventListener('click', () => help.showModal());
  $('#help-close').addEventListener('click', () => help.close());
  help.addEventListener('click', (e) => { if (e.target === help) help.close(); });
}

/** Opens the SSE stream; EventSource reconnects by itself. */
function connect() {
  const es = new EventSource('/api/events');
  es.onopen = () => setConn('live');
  es.onerror = () => setConn('reconnecting');
  es.addEventListener('printer.updated', (e) => renderPrinter(JSON.parse(e.data)));
  for (const type of ['job.started', 'job.finished', 'job.updated']) {
    es.addEventListener(type, (e) => upsertJob(JSON.parse(e.data)));
  }
  es.addEventListener('job.deleted', (e) => removeJobsOf(JSON.parse(e.data).printer));
}

/** Loads printers and recent jobs, then starts the live stream. */
async function init() {
  initChrome();
  $('#filter').addEventListener('change', (e) => {
    state.filter = e.target.value;
    for (const card of $('#joblist').children) card.hidden = !!state.filter && state.filter !== card.dataset.printer;
  });
  connect();
  const printers = await api('GET', '/api/printers');
  printers.forEach(renderPrinter);
  const lists = await Promise.all(printers.map((p) => api('GET', `/api/printers/${encodeURIComponent(p.name)}/jobs?limit=50`)));
  lists.flat().sort((a, b) => (a.started_at < b.started_at ? -1 : 1)).forEach(upsertJob);
}

init().catch((e) => { $('#conn').textContent = t('error') + ': ' + e.message; });
