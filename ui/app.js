import { LANGS, KEYS, PACK } from './i18n.js';

const $ = (id) => document.getElementById(id);

const KIND_TONE = {
  append_only: 'success',
  volatile_literal_in_prefix: 'danger',
  mid_conversation_system: 'danger',
  tools_after_contents: 'warn',
  key_reorder: 'danger',
  array_reorder: 'danger',
  whitespace_only: 'warn',
  below_min_tokens: 'warn',
  insufficient_data: 'info',
  value_changed: 'warn',
  type_changed: 'warn'
};

let lastReport = null;
let lastRaw = { a: '', b: '' };
let lang = 'ru';
let remembered = false;
let boot = null;

function t(key, vars) {
  const i = KEYS.indexOf(key);
  const row = PACK[lang] || PACK.en;
  let s = (i >= 0 && row && row[i]) ? row[i] : ((i >= 0 && PACK.en[i]) ? PACK.en[i] : key);
  if (vars) s = s.replace(/\$\{(\w+)\}/g, (_, k) => String(vars[k] ?? ''));
  return s;
}

function detectLang() {
  try {
    const saved = localStorage.getItem('cachelab-lang');
    if (saved && PACK[saved]) return saved;
  } catch { /* ignore */ }
  const nav = String(navigator.language || 'en').slice(0, 2).toLowerCase();
  return PACK[nav] ? nav : 'en';
}

function resolvedTheme() {
  try {
    const saved = localStorage.getItem('cachelab-theme');
    if (saved === 'light' || saved === 'dark') return saved;
  } catch { /* ignore */ }
  return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

function applyTheme(name) {
  const next = name === 'dark' ? 'dark' : 'light';
  document.documentElement.setAttribute('data-theme', next);
  try { localStorage.setItem('cachelab-theme', next); } catch { /* ignore */ }
  if ($('theme')) $('theme').value = next;
}

function applyI18n() {
  document.documentElement.lang = lang;
  const meta = LANGS.find((l) => l.id === lang);
  document.documentElement.dir = meta && meta.dir === 'rtl' ? 'rtl' : 'ltr';
  document.title = t('title');
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    el.textContent = t(el.getAttribute('data-i18n'));
  });
  document.querySelectorAll('[data-i18n-placeholder]').forEach((el) => {
    el.setAttribute('placeholder', t(el.getAttribute('data-i18n-placeholder')));
  });
  document.querySelectorAll('[data-i18n-aria]').forEach((el) => {
    el.setAttribute('aria-label', t(el.getAttribute('data-i18n-aria')));
  });
  const key = $('auth-key');
  if (key && $('btn-show-key')) {
    $('btn-show-key').textContent = key.type === 'password' ? t('show') : t('hide');
  }
  if (remembered) {
    $('auth').placeholder = t('ph_remembered');
    $('auth-key').placeholder = t('ph_remembered');
  }
  if ($('lang')) $('lang').value = lang;
  syncPrefs();
  if (lastReport) renderReport(lastReport, lastRaw);
  if ($('payload') && $('payload').value.trim()) refreshEst().catch(() => {});
}

function fillLangs() {
  const sel = $('lang');
  sel.innerHTML = '';
  for (const l of LANGS) {
    const o = document.createElement('option');
    o.value = l.id;
    o.textContent = l.name;
    sel.appendChild(o);
  }
}

function selectedLabel(sel) {
  const o = sel && sel.selectedOptions && sel.selectedOptions[0];
  return o ? o.textContent : '';
}

function rebuildPrefList(sel, list) {
  if (!sel || !list) return;
  list.innerHTML = '';
  for (const o of sel.options) {
    const li = document.createElement('li');
    li.setAttribute('role', 'option');
    li.id = sel.id + '-opt-' + (o.value || 'x');
    li.dataset.value = o.value;
    li.textContent = o.textContent;
    li.tabIndex = -1;
    const on = !!o.selected;
    li.classList.toggle('is-on', on);
    li.setAttribute('aria-selected', on ? 'true' : 'false');
    list.appendChild(li);
  }
}

function syncPrefs() {
  const theme = $('theme');
  const langSel = $('lang');
  if ($('theme-value')) $('theme-value').textContent = selectedLabel(theme);
  if ($('lang-value')) $('lang-value').textContent = selectedLabel(langSel);
  if ($('theme-btn')) $('theme-btn').setAttribute('aria-label', t('theme') + ': ' + selectedLabel(theme));
  if ($('lang-btn')) $('lang-btn').setAttribute('aria-label', t('lang') + ': ' + selectedLabel(langSel));
  rebuildPrefList(theme, $('theme-list'));
  rebuildPrefList(langSel, $('lang-list'));
}

function closePrefs() {
  document.querySelectorAll('.pref.open').forEach((wrap) => {
    wrap.classList.remove('open');
    const list = wrap.querySelector('.pref-list');
    const btn = wrap.querySelector('.pref-btn');
    if (list) list.hidden = true;
    if (btn) btn.setAttribute('aria-expanded', 'false');
  });
}

function openPref(wrap) {
  closePrefs();
  wrap.classList.add('open');
  const list = wrap.querySelector('.pref-list');
  const btn = wrap.querySelector('.pref-btn');
  if (list) list.hidden = false;
  if (btn) btn.setAttribute('aria-expanded', 'true');
  const on = list && list.querySelector('.is-on');
  if (on) on.focus();
}

function bindPref(wrapId, selId) {
  const wrap = $(wrapId);
  const sel = $(selId);
  const btn = wrap.querySelector('.pref-btn');
  const list = wrap.querySelector('.pref-list');
  btn.addEventListener('click', (e) => {
    e.stopPropagation();
    if (wrap.classList.contains('open')) closePrefs();
    else openPref(wrap);
  });
  list.addEventListener('click', (e) => {
    const li = e.target.closest('li');
    if (!li) return;
    sel.value = li.dataset.value;
    sel.dispatchEvent(new Event('change'));
    syncPrefs();
    closePrefs();
    btn.focus();
  });
  btn.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      openPref(wrap);
    }
  });
  list.addEventListener('keydown', (e) => {
    const items = [...list.querySelectorAll('li')];
    const i = items.indexOf(document.activeElement);
    if (e.key === 'Escape') {
      e.preventDefault();
      closePrefs();
      btn.focus();
    } else if (e.key === 'ArrowDown') {
      e.preventDefault();
      (items[i + 1] || items[0]).focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      (items[i - 1] || items[items.length - 1]).focus();
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      if (i >= 0) items[i].click();
    }
  });
}

async function api(path, opt) {
  const r = await fetch(path, opt);
  const text = await r.text();
  let data;
  try { data = JSON.parse(text); } catch { data = { error: text }; }
  if (!r.ok) throw new Error(data.error || text || r.status);
  return data;
}

function humanizeError(msg, payload) {
  const s = String(msg || '');
  if (s === 'empty input') return t('err_empty');
  const jsony = /jsonx|invalid character|json array|trailing|unexpected/i.test(s);
  const lineM = s.match(/line (\d+)/i);
  if (!jsony && !lineM) return s;
  let line = lineM ? Number(lineM[1]) : 1;
  let col = 1;
  const atM = s.match(/\bat (\d+)/);
  if (atM && payload) {
    const off = Number(atM[1]);
    const before = String(payload).slice(0, off);
    const parts = before.split('\n');
    line = parts.length;
    col = parts[parts.length - 1].length + 1;
  }
  return t('err_json', { line, col });
}

function showErr(msg) {
  const el = $('err');
  const field = $('payload');
  if (!msg) {
    el.hidden = true;
    el.textContent = '';
    field.removeAttribute('aria-invalid');
    return;
  }
  el.hidden = false;
  el.textContent = msg;
  field.setAttribute('aria-invalid', 'true');
  field.focus();
}

function fillModels(models) {
  const sel = $('model');
  sel.innerHTML = '';
  for (const m of models) {
    const o = document.createElement('option');
    o.value = m.id;
    o.textContent = `${m.display} · min ${m.minCacheTokens}`;
    if (m.id === 'gemini-4-hydrogen') o.selected = true;
    sel.appendChild(o);
  }
}

function fillScenarios(rows) {
  const sel = $('scenario');
  for (const s of rows) {
    const o = document.createElement('option');
    o.value = s.id;
    o.textContent = s.id;
    sel.appendChild(o);
  }
}

function setScreen(name) {
  $('empty').hidden = name !== 'empty';
  $('skeleton').hidden = name !== 'skeleton';
  $('result').hidden = name !== 'result';
}

function renderTape(report) {
  const tape = $('tape');
  tape.innerHTML = '';
  const segs = report.segments || [];
  if (!segs.length) {
    tape.style.gridTemplateColumns = '1fr';
    const el = document.createElement('span');
    el.className = 'seg dead';
    el.textContent = t('no_seg');
    el.setAttribute('aria-label', t('no_seg'));
    tape.appendChild(el);
    return;
  }
  tape.style.gridTemplateColumns = segs.map((s) => `minmax(0, ${Math.max(s.tokens, 1)}fr)`).join(' ');
  for (const s of segs) {
    const el = document.createElement('span');
    el.className = 'seg ' + (s.stable ? 'ok' : 'dead');
    el.textContent = s.name;
    const state = s.stable ? t('state_ok') : t('state_dead');
    el.setAttribute('aria-label', `${s.name}: ${s.tokens} токенов, ${state}`);
    tape.appendChild(el);
  }
}

function scenarioUsd(report, name) {
  const s = (report.cost?.scenarios || []).find((x) => x.name === name);
  if (!s || s.monthlyUsd == null || s.monthlyUsd === '') return null;
  const n = Number(s.monthlyUsd);
  return Number.isFinite(n) ? n : null;
}

function kindCopy(kind) {
  const key = 'k_' + kind;
  if (KEYS.indexOf(key) < 0) {
    return { text: t('look_tech'), action: '', tone: 'info' };
  }
  return { text: t(key), action: t('ka_' + kind), tone: KIND_TONE[kind] || 'info' };
}

function implicitHit(report) {
  const s = (report.cost?.scenarios || []).find((x) => x.name === 'implicit');
  if (!s || s.assumedHitRate == null || s.assumedHitRate === '' || s.assumedHitRate === 'null') return null;
  const n = Number(s.assumedHitRate);
  return Number.isFinite(n) ? n : null;
}

function bannerCopy(report) {
  const d = report.divergence || {};
  const copy = kindCopy(d.kind);
  if (d.kind !== 'volatile_literal_in_prefix') return copy;
  const h = implicitHit(report);
  if (h == null) {
    return { text: t('banner_h_unknown'), action: copy.action, tone: copy.tone };
  }
  if (h >= 0.9) {
    return { text: t('banner_h_high'), action: copy.action, tone: copy.tone };
  }
  return copy;
}

function renderReport(report, pair) {
  lastReport = report;
  setScreen('result');
  const d = report.divergence || {};
  const insufficient = d.kind === 'insufficient_data';
  const passes = !!report.thresholds?.passes;
  if (insufficient) {
    $('kpi-stable').textContent = t('na');
    $('kpi-burn').textContent = t('na');
    $('kpi-save').textContent = t('na');
    $('kpi-save-card').classList.add('muted');
    $('kpi-save-card').classList.remove('ok-tone');
  } else {
    const pct = Math.round((report.prefix?.stableRatio || 0) * 100);
    $('kpi-stable').textContent = pct + '%';
    $('kpi-burn').textContent = String(report.prefix?.volatileTokens ?? t('na')) + t('tok');
    const nc = scenarioUsd(report, 'no-cache');
    const impl = scenarioUsd(report, 'implicit');
    const card = $('kpi-save-card');
    const diverged = !!d.diverged;
    const okSave = !diverged && passes;
    const hint = $('kpi-save-hint');
    if (!passes || impl == null || nc == null) {
      $('kpi-save').textContent = t('na');
      card.classList.add('muted');
      card.classList.remove('ok-tone');
    } else {
      const saved = Math.max(0, nc - impl);
      $('kpi-save').textContent = '$' + saved.toFixed(2);
      card.classList.toggle('muted', !okSave);
      card.classList.toggle('ok-tone', okSave);
    }
    if (hint) hint.textContent = diverged ? t('kpi_save_fix') : t('kpi_save_h');
  }
  const copy = bannerCopy(report);
  $('banner').dataset.tone = copy.tone;
  $('banner-text').textContent = copy.text;
  $('banner-action').textContent = copy.action;
  const facts = [];
  facts.push(`${t('requests')} ${report.input?.requests ?? t('na')}`);
  facts.push(`${t('kind_l')} ${d.kind || t('na')}`);
  facts.push(`${t('path_l')} ${d.path || t('na')}`);
  if (insufficient) {
    facts.push(t('shift'));
  } else {
    facts.push(`${t('offset_l')} ${d.offset ?? t('na')} · ${t('chars_l')} ${d.offsetChars ?? t('na')}`);
  }
  facts.push(`min ${report.thresholds?.minimumTokens} · ${passes ? t('thr_ok') : t('thr_no')}`);
  if (report.cost?.pricesAsOf) facts.push(`${t('price_l')} ${report.cost.pricesAsOf}`);
  $('facts').innerHTML = facts.map((x) => `<div>${escapeHtml(x)}</div>`).join('');
  $('assumption').textContent = report.cost?.assumption ? `${t('assumption')} ${report.cost.assumption}` : '';
  $('json-out').textContent = JSON.stringify(report, null, 2);
  $('json-out').hidden = false;
  renderTape(report);
  if (pair) {
    paintDiff(pair.a, pair.b, d);
    lastRaw = pair;
  }
  $('diff-meta').textContent = insufficient ? '' : `${t('diff_pos')} ${d.offsetChars ?? d.offset ?? t('na')}`;
  $('off-a').textContent = typeof d.offsetA === 'number' ? `· ${d.offsetA}` : '';
  $('off-b').textContent = typeof d.offsetB === 'number' ? `· ${d.offsetB}` : '';
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function paintDiff(a, b, d) {
  const hasA = d && typeof d.offsetA === 'number';
  const hasB = d && (typeof d.offsetB === 'number' || typeof d.offsetChars === 'number');
  if (!hasA || !hasB) {
    $('before').textContent = a || '';
    $('after').textContent = b || '';
    return;
  }
  $('before').innerHTML = highlight(a, d.offsetA);
  $('after').innerHTML = highlight(b, typeof d.offsetB === 'number' ? d.offsetB : d.offsetChars);
}

function highlight(text, offset) {
  if (text == null) return '';
  const s = String(text);
  if (offset == null || offset < 0 || offset > s.length) return escapeHtml(s);
  return escapeHtml(s.slice(0, offset)) + '<mark class="mark">' + escapeHtml(s.slice(offset, Math.min(s.length, offset + 24))) + '</mark>' + escapeHtml(s.slice(Math.min(s.length, offset + 24)));
}

function credValue() {
  return $('auth-kind').value === 'service-account' ? ($('auth').value || '') : ($('auth-key').value || '');
}

function openLiveKey(focus) {
  const box = $('live-key');
  if (box) box.open = true;
  if (!focus) return;
  const sa = $('auth-kind').value === 'service-account';
  const el = sa ? $('auth') : $('auth-key');
  if (el) el.focus();
}

function syncAuthKind() {
  const sa = $('auth-kind').value === 'service-account';
  $('auth-sa-wrap').hidden = !sa;
  $('auth-key-wrap').hidden = sa;
}

function analyzeBody() {
  const every = $('volatile-every').value;
  return {
    payload: $('payload').value,
    model: $('model').value,
    mode: $('mode').value,
    segmentOrder: $('segment-order').value,
    requestsPerMonth: Number($('rpm').value) || 10000,
    ttlHours: Number($('ttl-hours').value) || 1,
    volatileEvery: every === 'auto' ? '' : every,
    includeSnippets: $('include-snippets').checked
  };
}

async function doAnalyze() {
  showErr('');
  const body = analyzeBody();
  if (!String(body.payload || '').trim()) {
    if (credValue().trim()) {
      showErr(t('err_in_key'));
      return;
    }
    showErr(t('err_empty'));
    return;
  }
  setScreen('skeleton');
  try {
    const data = await api('/api/analyze', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
    renderReport(data.report, data.pair);
  } catch (e) {
    if (lastReport) setScreen('result');
    else setScreen('empty');
    showErr(humanizeError(e.message, body.payload));
  }
}

function livePayload() {
  return { ...analyzeBody(), authKind: $('auth-kind').value, credential: credValue(), project: '', location: 'global' };
}

function credComplete(kind, val) {
  const s = String(val || '').trim();
  if (!s) return false;
  if (kind === 'service-account') return looksLikeServiceAccount(s);
  return s.length >= 32 && !s.startsWith('{');
}

function saveCred(kind) {
  const val = kind === 'service-account' ? ($('auth').value || '') : ($('auth-key').value || '');
  if (!credComplete(kind, val)) return;
  api('/api/auth', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ authKind: kind, credential: String(val).trim() })
  }).catch(() => {});
}

let saveT = 0;
function scheduleSaveCred(kind) {
  clearTimeout(saveT);
  saveT = setTimeout(() => saveCred(kind), 700);
}

async function doLive() {
  showErr('');
  if (!credValue().trim()) {
    showErr(t('help_key'));
    openLiveKey(true);
    return;
  }
  const est = await api('/api/live/estimate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(livePayload())
  });
  $('live-est').textContent = t('live_est', { usd: est.usd, cap: est.cap, n: est.calls });
  $('btn-live').disabled = !est.ok;
  if (!est.ok) {
    showErr(est.reason || t('over_cap'));
    return;
  }
  if (!confirm(t('confirm_live', { n: est.calls, usd: est.usd }))) return;
  const data = await api('/api/live', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(livePayload())
  });
  renderReport(data.report, data.pair);
}

let estTimer = 0;
function scheduleEst() {
  $('btn-live').disabled = true;
  clearTimeout(estTimer);
  estTimer = setTimeout(() => refreshEst().catch(() => { $('btn-live').disabled = true; }), 400);
}

async function refreshEst() {
  if (!$('payload').value.trim()) {
    $('live-est').textContent = '';
    $('btn-live').disabled = true;
    return;
  }
  const est = await api('/api/live/estimate', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(livePayload())
  });
  $('live-est').textContent = t('live_est', { usd: est.usd, cap: est.cap, n: est.calls });
  $('btn-live').disabled = !est.ok;
}

function confirmReplace() {
  if ($('payload').value.trim()) return confirm(t('confirm_replace'));
  return true;
}

async function loadDemo(fill) {
  const data = await api('/api/demo');
  if (fill) {
    if (!confirmReplace()) return;
    $('payload').value = data.payload;
    scheduleEst();
  }
  if (data.report) renderReport(data.report, data.pair);
}

async function loadScenario(id) {
  if (!id) return;
  if (!confirmReplace()) return;
  const data = await api('/api/scenario/' + encodeURIComponent(id));
  $('payload').value = data.payload;
  scheduleEst();
  if (data.report) renderReport(data.report, data.pair);
}

function addSecondRequest() {
  const raw = $('payload').value.trim();
  if (!raw) {
    showErr(t('err_first'));
    return;
  }
  const lines = raw.split(/\n/).filter((l) => l.trim());
  if (lines.length >= 2) {
    showErr(t('err_two'));
    return;
  }
  const first = lines[0];
  let second = first.replace(/("text"\s*:\s*")([^"]*)"/, '$1$2 next"');
  if (second === first) second = first.replace(/\}$/, ',"x":1}');
  $('payload').value = first + '\n' + second;
  doAnalyze().catch((e) => showErr(humanizeError(e.message, $('payload').value)));
}

function looksLikeServiceAccount(text) {
  const s = String(text || '').trim();
  if (!s.startsWith('{')) return false;
  if (/"type"\s*:\s*"service_account"/.test(s)) return true;
  try {
    const o = JSON.parse(s);
    return !!(o && o.type === 'service_account' && (o.private_key || o.client_email));
  } catch {
    return false;
  }
}

function applyCredentialOrPayload(text, preferred) {
  showErr('');
  const raw = String(text || '');
  if (looksLikeServiceAccount(raw)) {
    $('auth-kind').value = 'service-account';
    syncAuthKind();
    $('auth').value = raw.trim();
    const email = (raw.match(/"client_email"\s*:\s*"([^"]+)"/) || [])[1] || 'service account';
    if ($('sa-status')) $('sa-status').textContent = t('loaded') + ' ' + email;
    saveCred('service-account');
    openLiveKey(false);
    return 'sa';
  }
  if (preferred === 'sa') {
    $('auth').value = raw.trim();
    saveCred('service-account');
    openLiveKey(false);
    return 'sa';
  }
  if (preferred === 'key') {
    $('auth-key').value = raw.trim();
    $('auth-key').dispatchEvent(new Event('input', { bubbles: true }));
    saveCred('api-key');
    openLiveKey(false);
    return 'key';
  }
  $('payload').value = raw;
  $('payload').dispatchEvent(new Event('input', { bubbles: true }));
  scheduleEst();
  return 'payload';
}

function insertAtCursor(el, text) {
  const v = el.value || '';
  const start = el.selectionStart == null ? v.length : el.selectionStart;
  const end = el.selectionEnd == null ? v.length : el.selectionEnd;
  el.value = v.slice(0, start) + text + v.slice(end);
  const pos = start + text.length;
  try { el.setSelectionRange(pos, pos); } catch { /* password fields in some browsers */ }
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

async function pasteInto(preferred) {
  showErr('');
  let text = '';
  try {
    if (navigator.clipboard && navigator.clipboard.readText) {
      text = await navigator.clipboard.readText();
    }
  } catch {
    text = '';
  }
  if (!text) {
    const target = preferred === 'sa' ? $('auth') : preferred === 'key' ? $('auth-key') : $('payload');
    target.focus();
    showErr(t('err_clip'));
    return;
  }
  applyCredentialOrPayload(text, preferred);
}

function bindPaste(el, preferred) {
  el.addEventListener('paste', (e) => {
    const t = e.clipboardData?.getData('text/plain') || e.clipboardData?.getData('text') || '';
    if (!t) return;
    if (looksLikeServiceAccount(t) && preferred !== 'sa') {
      e.preventDefault();
      applyCredentialOrPayload(t, 'sa');
      return;
    }
    if (preferred === 'key' || preferred === 'sa') {
      e.preventDefault();
      applyCredentialOrPayload(t, preferred);
    }
  });
}

function bindFile(input, preferred) {
  input.addEventListener('change', async () => {
    const f = input.files && input.files[0];
    input.value = '';
    if (!f) return;
    applyCredentialOrPayload(await f.text(), preferred);
  });
}

function download(name, body, type) {
  const blob = new Blob([body], { type });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  URL.revokeObjectURL(a.href);
}

$('btn-analyze').onclick = () => doAnalyze().catch((e) => showErr(humanizeError(e.message, $('payload').value)));
$('btn-live').onclick = () => doLive().catch((e) => showErr(e.message));
$('btn-demo').onclick = () => loadDemo(true).catch((e) => showErr(e.message));
$('ex-date').onclick = () => loadDemo(true).catch((e) => showErr(e.message));
$('ex-system').onclick = () => loadScenario('mid-conversation-system').catch((e) => showErr(e.message));
$('ex-own').onclick = () => { $('payload').focus(); };
$('btn-paste').onclick = () => pasteInto('payload');
$('btn-paste-key').onclick = () => pasteInto('key');
$('btn-paste-sa').onclick = () => pasteInto('sa');
$('btn-file').onclick = () => $('file-payload').click();
$('btn-file-sa').onclick = () => $('file-sa').click();
bindPaste($('payload'), 'payload');
bindPaste($('auth-key'), 'key');
bindPaste($('auth'), 'sa');
bindFile($('file-payload'), 'payload');
bindFile($('file-sa'), 'sa');
$('btn-clear').onclick = () => {
  $('payload').value = '';
  scheduleEst();
  lastReport = null;
  setScreen('empty');
  showErr('');
};
$('btn-second').onclick = () => addSecondRequest();
$('auth-kind').onchange = syncAuthKind;
syncAuthKind();
$('btn-show-key').onclick = () => {
  const el = $('auth-key');
  const show = el.type === 'password';
  el.type = show ? 'text' : 'password';
  $('btn-show-key').textContent = show ? t('hide') : t('show');
};
$('btn-scenarios').onclick = async () => {
  const panel = $('scenarios-panel');
  panel.hidden = !panel.hidden;
  if (panel.hidden) return;
  const data = await api('/api/scenarios');
  const tb = $('scenario-rows');
  tb.innerHTML = '';
  for (const r of data.rows) {
    const tr = document.createElement('tr');
    tr.innerHTML = `<td>${escapeHtml(r.id)}</td><td>${escapeHtml(r.verdict || '')}</td><td class="${r.hit}">${escapeHtml(r.hit)}</td><td><code>${escapeHtml(r.kind)}</code></td><td>${escapeHtml(r.detail)}</td>`;
    tb.appendChild(tr);
  }
};
$('scenario').onchange = () => loadScenario($('scenario').value).catch((e) => showErr(e.message));
$('include-snippets').onchange = () => {
  if ($('payload').value.trim()) doAnalyze().catch((e) => showErr(humanizeError(e.message, $('payload').value)));
};
$('btn-html').onclick = async () => {
  const data = await api('/api/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ format: 'html', ...analyzeBody() }) });
  download('cachelab-report.html', data.body, 'text/html');
};
$('btn-md').onclick = async () => {
  const data = await api('/api/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ format: 'md', ...analyzeBody() }) });
  download('cachelab-report.md', data.body, 'text/markdown');
};
$('btn-json').onclick = async () => {
  const data = await api('/api/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ format: 'json', ...analyzeBody() }) });
  await navigator.clipboard.writeText(data.body);
};
$('auth-key').addEventListener('input', () => scheduleSaveCred('api-key'));
$('auth-key').addEventListener('blur', () => saveCred('api-key'));
$('auth').addEventListener('input', () => scheduleSaveCred('service-account'));
$('auth').addEventListener('blur', () => saveCred('service-account'));
$('btn-forget').onclick = () => api('/api/auth', { method: 'DELETE' }).then(() => {
  $('auth').value = '';
  $('auth-key').value = '';
  if ($('sa-status')) $('sa-status').textContent = '';
  if ($('remember')) $('remember').checked = false;
  remembered = false;
  applyI18n();
});
['payload', 'model', 'volatile-every', 'ttl-hours', 'rpm'].forEach((id) => {
  const el = $(id);
  el.addEventListener('input', scheduleEst);
  el.addEventListener('change', () => {
    scheduleEst();
    if (id === 'volatile-every' || id === 'ttl-hours' || id === 'model' || id === 'rpm') {
      if ($('payload').value.trim()) doAnalyze().catch((e) => showErr(humanizeError(e.message, $('payload').value)));
    }
  });
});

const before = $('before');
const after = $('after');
before.addEventListener('scroll', () => { after.scrollTop = before.scrollTop; after.scrollLeft = before.scrollLeft; });
after.addEventListener('scroll', () => { before.scrollTop = after.scrollTop; before.scrollLeft = after.scrollLeft; });

['dragenter', 'dragover'].forEach((ev) => {
  window.addEventListener(ev, (e) => { e.preventDefault(); document.body.classList.add('drag'); });
});
['dragleave', 'drop'].forEach((ev) => {
  window.addEventListener(ev, (e) => { e.preventDefault(); document.body.classList.remove('drag'); });
});
window.addEventListener('drop', async (e) => {
  const f = e.dataTransfer?.files?.[0];
  if (!f) return;
  const text = await f.text();
  const where = applyCredentialOrPayload(text, 'payload');
  if (where === 'payload') doAnalyze().catch((err) => showErr(humanizeError(err.message, $('payload').value)));
});

if ($('printed-at')) $('printed-at').textContent = new Date().toISOString().slice(0, 10);

$('theme').value = resolvedTheme();
$('theme').onchange = () => applyTheme($('theme').value);
fillLangs();
lang = detectLang();
$('lang').value = lang;
$('lang').onchange = () => {
  lang = PACK[$('lang').value] ? $('lang').value : 'en';
  try { localStorage.setItem('cachelab-lang', lang); } catch { /* ignore */ }
  applyI18n();
};
bindPref('pref-theme', 'theme');
bindPref('pref-lang', 'lang');
document.addEventListener('click', (e) => {
  if (!e.target.closest('.pref')) closePrefs();
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') closePrefs();
});

boot = await api('/api/meta');
fillModels(boot.models);
fillScenarios(boot.scenarios);
remembered = !!boot.remembered;
if ($('remember')) $('remember').checked = remembered;
applyI18n();
setScreen('empty');
