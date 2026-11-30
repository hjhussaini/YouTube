const API = {
  login: '/api/auth/login',
  logout: '/api/auth/logout',
  status: '/api/status',
  chat: '/api/chat',
  confirmation: '/api/confirmation',
};

const state = {
  authenticated: false,
  user: null,
  connectionState: 'checking',
  messages: [],
  context: { series_id: '', episode_number: 0, run_id: '' },
  pendingConfirmation: null,
  tasks: [],
  artifacts: [],
  conflicts: [],
  nextActions: [],
  inFlight: false,
  lastError: null,
  filter: 'all',
};

const els = {};
const STORAGE_KEY = 'youtube-web-ui';

function qs(id) { return document.getElementById(id); }
function qsa(sel, root = document) { return [...root.querySelectorAll(sel)]; }

function init() {
  [
    'login-view','login-form','login-error','login-submit','shell','connection-status','user-label','refresh-status','logout-btn',
    'messages','composer-form','composer-input','send-btn','composer-status','confirmation-inline','tasks-list','artifacts-list',
    'conflicts-list','next-actions-list','context-chips','run-meta','conversation-list','new-chat','sidebar','details-panel',
    'sidebar-toggle','details-toggle','drawer-backdrop','modal-root','toast-region'
  ].forEach(id => els[id] = qs(id));
  bindEvents();
  restoreUiPrefs();
  bootstrap().catch(err => showToast(safeText(err?.message) || 'Unable to start.', 'error'));
}

function bindEvents() {
  els['login-form'].addEventListener('submit', onLogin);
  els['composer-form'].addEventListener('submit', onSend);
  els['composer-input'].addEventListener('input', onComposerInput);
  els['composer-input'].addEventListener('keydown', onComposerKeydown);
  els['logout-btn'].addEventListener('click', onLogout);
  els['refresh-status'].addEventListener('click', () => refreshStatus(true));
  els['new-chat'].addEventListener('click', newChat);
  els['sidebar-toggle'].addEventListener('click', () => toggleDrawer('sidebar', true));
  els['details-toggle'].addEventListener('click', () => toggleDrawer('details-panel', true));
  els['drawer-backdrop'].addEventListener('click', closeDrawers);
  qsa('[data-close-drawer]').forEach(btn => btn.addEventListener('click', closeDrawers));
  qsa('input[name="filter"]').forEach(r => r.addEventListener('change', e => { state.filter = e.target.value; renderMessages(); }));
  document.addEventListener('click', onDocumentClick);
  window.addEventListener('resize', () => { if (window.innerWidth > 900) closeDrawers(); });
}

async function bootstrap() {
  setConnection('checking', 'Checking');
  const resp = await api(API.status, { method: 'GET' });
  if (resp.status === 'auth_required') {
    showLogin();
    return;
  }
  if (resp.status === 'completed') {
    applyAuth(resp);
    showShell();
    addSystemMessage('Signed in. How can I help with your series?');
    return;
  }
  showLogin(resp.error || resp.message || 'Sign in to continue.');
}

async function onLogin(e) {
  e.preventDefault();
  if (state.inFlight) return;
  const username = qs('username').value.trim();
  const password = qs('password').value;
  els['login-error'].textContent = '';
  if (!username || !password) {
    els['login-error'].textContent = 'Username and password are required.';
    return;
  }
  setInFlight(true, els['login-submit'], 'Signing in...');
  try {
    const resp = await api(API.login, { method: 'POST', body: { username, password } });
    if (resp.status !== 'completed') {
      els['login-error'].textContent = 'Unable to sign in. Check your credentials and try again.';
      setConnection('error', 'Auth required');
      return;
    }
    applyAuth(resp);
    qs('password').value = '';
    showShell();
    addSystemMessage(`Signed in as ${displayUser(state.user)}.`);
    setConnection('ok', 'Connected');
    showToast('Signed in.', 'success');
  } catch {
    els['login-error'].textContent = 'Unable to sign in. Check your credentials and try again.';
    setConnection('error', 'Unavailable');
  } finally {
    setInFlight(false, els['login-submit'], 'Sign in', 'check');
  }
}

async function onLogout() {
  if (state.inFlight) return;
  setInFlight(true, els['logout-btn']);
  try { await api(API.logout, { method: 'POST' }); } catch {}
  clearState();
  showLogin();
  showToast('Signed out.', 'success');
  setInFlight(false, els['logout-btn']);
}

async function refreshStatus(manual = false) {
  try {
    const resp = await api(API.status, { method: 'GET' });
    if (resp.status === 'auth_required') { handleAuthRequired(); return; }
    applyAuth(resp);
    setConnection('ok', 'Connected');
    if (manual) showToast('Status refreshed.', 'success');
  } catch {
    setConnection('error', 'Unavailable');
    if (manual) showToast('Gateway unavailable. Try again shortly.', 'error');
  }
}

async function onSend(e) {
  e.preventDefault();
  if (state.inFlight) return;
  const message = els['composer-input'].value.trim();
  if (!message) return;
  els['composer-input'].value = '';
  autoResizeComposer();
  updateSendState();
  addMessage({ role: 'user', content: message });
  await sendChat(message);
}

async function sendChat(message) {
  setInFlight(true, els['send-btn'], 'Sending...');
  setComposerStatusTyping(true);
  try {
    const resp = await api(API.chat, { method: 'POST', body: { message, ...state.context } });
    handleResponse(resp);
  } catch {
    setConnection('error', 'Unavailable');
    addMessage({ role: 'error', content: 'Gateway unavailable. Try again shortly.', retry: message });
  } finally {
    setComposerStatusTyping(false);
    setInFlight(false, els['send-btn'], 'Send', 'send');
    updateSendState();
  }
}

async function sendConfirmation(decision, targetType, targetId, editInstruction = '') {
  if (state.inFlight) return;
  const body = { decision, target_type: targetType, target_id: targetId, ...state.context };
  if (editInstruction) body.edit_instruction = editInstruction;
  setInFlight(true);
  setComposerStatusTyping(true);
  try {
    const resp = await api(API.confirmation, { method: 'POST', body });
    handleResponse(resp);
  } catch {
    showToast('Gateway unavailable. Try again shortly.', 'error');
  } finally {
    setComposerStatusTyping(false);
    setInFlight(false);
    renderConfirmation();
  }
}

function handleResponse(resp) {
  if (!resp || typeof resp !== 'object' || !resp.status) {
    addMessage({ role: 'error', content: 'Received an invalid response from the gateway.' });
    setConnection('error', 'Protocol error');
    return;
  }
  if (resp.status === 'auth_required') { handleAuthRequired(); return; }
  if (resp.user?.id) state.user = resp.user;
  if (resp.user_id && !state.user) state.user = { id: resp.user_id };
  if (resp.series_id) state.context.series_id = resp.series_id;
  if (resp.episode_number) state.context.episode_number = resp.episode_number;
  if (resp.run_id) state.context.run_id = resp.run_id;
  state.tasks = Array.isArray(resp.tasks) ? resp.tasks : state.tasks;
  state.artifacts = Array.isArray(resp.artifacts) ? resp.artifacts : state.artifacts;
  state.conflicts = Array.isArray(resp.conflicts) ? resp.conflicts : state.conflicts;
  state.nextActions = Array.isArray(resp.next_actions) ? resp.next_actions : state.nextActions;
  state.pendingConfirmation = resp.status === 'awaiting_confirmation' ? resp : null;
  setConnection(resp.status === 'error' ? 'error' : 'ok', labelForStatus(resp.status));
  addMessage({ role: resp.status === 'error' ? 'error' : 'assistant', content: resp.message || '', response: resp });
  renderAll();
  persistUiPrefs();
  if (resp.status === 'awaiting_confirmation') openConfirmationModal(resp);
}

function handleAuthRequired() {
  clearState();
  showLogin('Your session expired. Sign in again.');
  setConnection('warn', 'Auth required');
}

function applyAuth(resp) {
  state.authenticated = true;
  state.user = resp.user || state.user || null;
  setConnection('ok', 'Connected');
  renderChrome();
}

function showLogin(message = '') {
  state.authenticated = false;
  els['login-view'].hidden = false;
  els['shell'].hidden = true;
  els['login-error'].textContent = message;
  focusLoginField();
  renderChrome();
}

function focusLoginField() {
  const username = qs('username');
  if (!username || els['login-view'].hidden) return;
  requestAnimationFrame(() => {
    username.focus({ preventScroll: true });
    const end = username.value.length;
    try { username.setSelectionRange(end, end); } catch {}
  });
}

function showShell() {
  els['login-view'].hidden = true;
  els['shell'].hidden = false;
  renderAll();
  els['composer-input'].focus();
}

function clearState() {
  state.authenticated = false;
  state.user = null;
  state.messages = [];
  state.context = { series_id: '', episode_number: 0, run_id: '' };
  state.pendingConfirmation = null;
  state.tasks = []; state.artifacts = []; state.conflicts = []; state.nextActions = [];
  state.inFlight = false; state.lastError = null;
  els['modal-root'].innerHTML = '';
  renderAll();
}

function newChat() {
  state.messages = [];
  state.context = { series_id: '', episode_number: 0, run_id: '' };
  state.pendingConfirmation = null;
  state.tasks = []; state.artifacts = []; state.conflicts = []; state.nextActions = [];
  els['modal-root'].innerHTML = '';
  addSystemMessage('Started a new chat. Context cleared.');
  renderAll();
  closeDrawers();
}

function addSystemMessage(content) { addMessage({ role: 'system', content }); }
function addMessage(msg) {
  state.messages.push({ ...msg, id: crypto.randomUUID ? crypto.randomUUID() : String(Date.now() + Math.random()), at: new Date().toISOString() });
  renderMessages();
  saveConversation();
}
function renderAll() { renderChrome(); renderMessages(); renderDetails(); renderConfirmation(); renderConversationList(); }

function renderChrome() {
  els['user-label'].textContent = state.user ? displayUser(state.user) : 'Not signed in';
  renderChips(els['context-chips'], contextChips());
  renderChips(els['run-meta'], contextChips());
}

function contextChips() {
  const chips = [];
  if (state.context.series_id) chips.push({ label: 'series', value: state.context.series_id, copy: true });
  if (state.context.run_id) chips.push({ label: 'run', value: state.context.run_id, copy: true });
  if (state.context.episode_number) chips.push({ label: 'episode', value: String(state.context.episode_number) });
  if (state.user?.role) chips.push({ label: 'role', value: state.user.role });
  return chips;
}

function renderChips(root, chips) {
  root.innerHTML = '';
  if (!chips.length) { root.innerHTML = '<span class="muted">No active context.</span>'; return; }
  for (const chip of chips) {
    const btn = document.createElement(chip.copy ? 'button' : 'span');
    btn.className = 'chip' + (chip.copy ? ' chip-copy' : '');
    if (chip.copy) { btn.type = 'button'; btn.dataset.copy = chip.value; btn.title = 'Copy to clipboard'; }
    const label = document.createElement('span');
    label.textContent = chip.label + ': ';
    const value = document.createElement('code');
    value.textContent = chip.value;
    btn.append(label, value);
    root.appendChild(btn);
  }
}

function setConnection(kind, text) {
  state.connectionState = kind;
  const el = els['connection-status'];
  el.textContent = text;
  el.className = 'status-pill ' + (kind === 'ok' ? 'status-ok' : kind === 'warn' ? 'status-warn' : kind === 'error' ? 'status-error' : 'status-idle');
}

function labelForStatus(status) {
  return ({ auth_required: 'Auth required', needs_input: 'Needs input', in_progress: 'In progress', awaiting_confirmation: 'Awaiting confirmation', completed: 'Completed', error: 'Error' })[status] || status;
}

function displayUser(user) { return user?.display_name || user?.username || user?.id || 'User'; }
function safeText(v) { return String(v ?? '').replace(/[<>]/g, ''); }

function renderMessages() {
  const root = els['messages'];
  root.innerHTML = '';
  const filtered = state.messages.filter(m => {
    if (state.filter === 'all') return true;
    if (state.filter === 'error') return m.role === 'error' || m.response?.status === 'error';
    if (state.filter === 'awaiting_confirmation') return m.response?.status === 'awaiting_confirmation';
    return true;
  });
  for (const msg of filtered) root.appendChild(renderMessage(msg));
  root.scrollTop = root.scrollHeight;
}

function renderMessage(msg) {
  const wrap = document.createElement('article');
  wrap.className = `message message-${msg.role || 'assistant'}`;
  if (msg.role !== 'user' && msg.role !== 'system') {
    const meta = document.createElement('div');
    meta.className = 'message-meta';
    meta.append(icon(msg.role === 'error' ? 'alert' : 'bot'), document.createTextNode(msg.role === 'error' ? 'Issue' : 'Studio'));
    wrap.appendChild(meta);
  }
  const content = document.createElement('div');
  content.className = 'message-content';
  content.textContent = msg.content || '';
  wrap.appendChild(content);
  if (msg.response) wrap.appendChild(renderStructured(msg.response));
  if (msg.retry) {
    const retry = document.createElement('button');
    retry.type = 'button'; retry.className = 'btn btn-secondary'; retry.style.marginTop = '12px'; retry.dataset.retry = msg.retry;
    retry.append(icon('refresh'), document.createTextNode('Retry'));
    wrap.appendChild(retry);
  }
  return wrap;
}

function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('class', 'icon');
  svg.setAttribute('aria-hidden', 'true');
  const use = document.createElementNS('http://www.w3.org/2000/svg', 'use');
  use.setAttribute('href', `/icons.svg#${name}`);
  svg.appendChild(use);
  return svg;
}

function renderStructured(resp) {
  const frag = document.createDocumentFragment();
  const meta = [];
  if (resp.run_id) meta.push(['run_id', resp.run_id]);
  if (resp.series_id) meta.push(['series_id', resp.series_id]);
  if (resp.episode_number) meta.push(['episode_number', String(resp.episode_number)]);
  if (resp.status) meta.push(['status', resp.status]);
  if (meta.length) frag.appendChild(structuredBlock('Response', kvList(meta)));

  if (Array.isArray(resp.tasks) && resp.tasks.length) {
    const list = el('div', 'task-list');
    for (const t of resp.tasks) {
      const item = el('div', 'task' + (resp.status === 'in_progress' ? ' shimmer' : ''));
      const left = el('div');
      left.append(el('div', 'title', textOr(t.task || t.agent || 'Task')));
      left.append(el('div', 'meta', textOr([t.agent, t.attempts ? `attempts: ${t.attempts}` : ''].filter(Boolean).join(' • '))));
      item.append(left, badge(t.status || 'pending'));
      list.appendChild(item);
    }
    frag.appendChild(structuredBlock('Tasks', list));
  }
  if (Array.isArray(resp.artifacts) && resp.artifacts.length) {
    const list = el('div', 'artifact-list');
    for (const a of resp.artifacts) list.appendChild(renderArtifact(a));
    frag.appendChild(structuredBlock('Artifacts', list));
  }
  if (Array.isArray(resp.conflicts) && resp.conflicts.length) {
    const list = el('div', 'conflict-list');
    for (const c of resp.conflicts) list.appendChild(renderConflict(c));
    frag.appendChild(structuredBlock('Conflicts', list));
  }
  if (Array.isArray(resp.next_actions) && resp.next_actions.length) {
    const list = el('div', 'action-list');
    resp.next_actions.forEach((a, i) => {
      const item = el('div', 'action');
      item.append(el('span', 'n', String(i + 1)), el('span', '', textOr(typeof a === 'string' ? a : JSON.stringify(a))));
      list.appendChild(item);
    });
    frag.appendChild(structuredBlock('Next actions', list));
  }
  return frag;
}

function renderArtifact(a) {
  const item = el('div', 'artifact');
  item.append(el('div', 'title', textOr(a.title || a.type || 'Artifact')));
  item.append(el('div', 'meta', textOr([a.type, a.version ? `v${a.version}` : '', a.status, a.id].filter(Boolean).join(' • '))));
  if (a.summary) item.append(el('div', '', textOr(a.summary)));
  const body = a.content || a.story || a.body || a.text;
  if (body) {
    const details = document.createElement('details');
    const summary = document.createElement('summary'); summary.textContent = 'Preview';
    const pre = document.createElement('pre'); pre.textContent = typeof body === 'string' ? body : JSON.stringify(body, null, 2);
    details.append(summary, pre);
    item.appendChild(details);
  }
  return item;
}

function renderConflict(c) {
  const item = el('div', 'conflict' + (String(c.severity).toLowerCase() === 'blocking' ? ' blocking' : ''));
  const head = el('div', 'task');
  head.append(el('div', 'title', textOr(c.description || c.message || 'Conflict')), badge(c.severity || 'warning'));
  item.appendChild(head);
  item.append(el('div', 'meta', textOr([c.owning_agent, c.canon_fact_id, c.id].filter(Boolean).join(' • '))));
  if (c.suggested_resolution) {
    const details = document.createElement('details');
    const summary = document.createElement('summary'); summary.textContent = 'Suggested resolution';
    const p = document.createElement('p'); p.textContent = c.suggested_resolution;
    details.append(summary, p); item.appendChild(details);
  }
  return item;
}

function structuredBlock(title, contentNode) {
  const block = el('div', 'structured-block');
  block.append(el('h4', '', title), contentNode);
  return block;
}
function kvList(rows) {
  const list = el('div', 'kv-list');
  for (const [k, v] of rows) {
    const row = el('div', 'kv');
    row.append(el('div', 'k', k), el('div', '', textOr(v)));
    list.appendChild(row);
  }
  return list;
}
function badge(status) { const b = el('span', `badge ${cssSafe(status)}`, textOr(status)); return b; }
function el(tag, cls = '', text = null) { const n = document.createElement(tag); if (cls) n.className = cls; if (text !== null) n.textContent = text; return n; }
function textOr(v) { return v == null ? '' : String(v); }
function cssSafe(v) { return String(v || '').toLowerCase().replace(/[^a-z0-9_-]+/g, '-'); }

function renderDetails() {
  renderDetailList(els['tasks-list'], state.tasks, t => {
    const item = el('div', 'task' + (t.status === 'in_progress' ? ' shimmer' : ''));
    const left = el('div');
    left.append(el('div', 'title', textOr(t.task || t.agent || 'Task')), el('div', 'meta', textOr(t.agent || '')));
    item.append(left, badge(t.status || 'pending')); return item;
  }, 'No tasks yet.');
  renderDetailList(els['artifacts-list'], state.artifacts, a => renderArtifact(a), 'No artifacts yet.');
  renderDetailList(els['conflicts-list'], state.conflicts, c => renderConflict(c), 'No conflicts reported.');
  renderDetailList(els['next-actions-list'], state.nextActions, (a, i) => {
    const item = el('div', 'action'); item.append(el('span', 'n', String(i + 1)), el('span', '', textOr(typeof a === 'string' ? a : JSON.stringify(a))));
    return item;
  }, 'No next actions.');
}
function renderDetailList(root, items, render, empty) {
  root.innerHTML = '';
  if (!items || !items.length) { root.className = 'detail-list empty-state'; root.textContent = empty; return; }
  root.className = 'detail-list';
  items.forEach((item, i) => root.appendChild(render(item, i)));
}

function renderConfirmation() {
  const root = els['confirmation-inline'];
  const pending = state.pendingConfirmation;
  if (!pending) { root.hidden = true; root.innerHTML = ''; return; }
  root.hidden = false;
  root.innerHTML = '';
  const h = document.createElement('h3'); h.append(icon('alert'), document.createTextNode('Confirmation required')); root.appendChild(h);
  const p = document.createElement('p'); p.className = 'muted'; p.textContent = pending.message || 'Review the artifacts before continuing.'; root.appendChild(p);
  root.appendChild(renderConfirmationActions(pending, false));
}

function renderConfirmationActions(pending, inModal) {
  const wrap = el('div', 'confirmation-actions');
  const target = primaryTarget(pending);
  const hasBlocking = (pending.conflicts || []).some(c => String(c.severity).toLowerCase() === 'blocking');
  const approve = button('Approve', 'check', 'btn btn-primary');
  approve.disabled = !target || state.inFlight;
  approve.addEventListener('click', () => sendConfirmation('approve', target.type, target.id));
  const edit = button('Edit', 'edit', 'btn btn-secondary');
  edit.disabled = !target || state.inFlight;
  edit.addEventListener('click', () => openConfirmationModal(pending, true));
  const reject = button('Reject', 'x', 'btn btn-danger');
  reject.disabled = !target || state.inFlight;
  reject.addEventListener('click', () => confirmReject(target));
  wrap.append(approve, edit, reject);
  if (hasBlocking) {
    const warn = el('p', 'muted', 'Blocking conflicts must be reviewed before approval.');
    warn.style.width = '100%'; warn.style.margin = '0'; warn.style.color = 'var(--danger)'; wrap.appendChild(warn);
  }
  if (inModal) {
    const note = el('p', 'muted', 'Decisions are sent through the gateway and scoped to your session.');
    note.style.width = '100%'; note.style.margin = '0'; wrap.appendChild(note);
  }
  return wrap;
}

function primaryTarget(pending) {
  const artifacts = pending.artifacts || [];
  if (artifacts.length === 1) return { type: artifacts[0].type || 'artifact', id: artifacts[0].id };
  if (pending.target_id) return { type: pending.target_type || artifacts[0]?.type || 'artifact', id: pending.target_id };
  if (artifacts[0]?.id) return { type: artifacts[0].type || 'artifact', id: artifacts[0].id };
  return null;
}

function openConfirmationModal(pending, focusEdit = false) {
  const root = els['modal-root']; root.innerHTML = '';
  if (!pending) return;
  const backdrop = el('div', 'modal-backdrop');
  backdrop.addEventListener('click', closeModal);
  const modal = el('section', 'modal panel');
  modal.setAttribute('role', 'dialog'); modal.setAttribute('aria-modal', 'true'); modal.setAttribute('aria-label', 'Confirmation required');
  const header = el('div', 'modal-header');
  const titleWrap = document.createElement('div');
  titleWrap.append(el('p', 'eyebrow', 'Human in the loop'), el('h2', '', 'Review pending work'));
  const close = button('', 'x', 'icon-btn'); close.setAttribute('aria-label', 'Close'); close.addEventListener('click', closeModal);
  header.append(titleWrap, close); modal.appendChild(header);
  modal.append(el('p', 'muted', pending.message || 'Review the draft, conflicts, and next actions before deciding.'));

  const artifacts = pending.artifacts || [];
  if (artifacts.length) {
    const sec = el('div', 'modal-section'); sec.append(el('h3', '', 'Artifacts'));
    const list = el('div', 'artifact-list'); artifacts.forEach(a => list.appendChild(renderArtifact(a))); sec.appendChild(list); modal.appendChild(sec);
  }
  const conflicts = pending.conflicts || [];
  if (conflicts.length) {
    const sec = el('div', 'modal-section'); sec.append(el('h3', '', 'Conflicts'));
    const list = el('div', 'conflict-list'); conflicts.forEach(c => list.appendChild(renderConflict(c))); sec.appendChild(list); modal.appendChild(sec);
  }
  if ((pending.next_actions || []).length) {
    const sec = el('div', 'modal-section'); sec.append(el('h3', '', 'Next actions'));
    const list = el('div', 'action-list');
    pending.next_actions.forEach((a, i) => { const item = el('div', 'action'); item.append(el('span','n',String(i+1)), el('span','',textOr(a))); list.appendChild(item); });
    sec.appendChild(list); modal.appendChild(sec);
  }

  const editSec = el('div', 'modal-section');
  editSec.append(el('h3', '', 'Request edits'));
  const editLabel = document.createElement('label'); editLabel.className = 'field';
  editLabel.append(el('span', '', 'Edit instruction'));
  const ta = document.createElement('textarea'); ta.id = 'edit-instruction'; ta.placeholder = 'Describe the change you want...'; ta.maxLength = 4000;
  editLabel.appendChild(ta); editSec.appendChild(editLabel); modal.appendChild(editSec);

  const actions = el('div', 'confirmation-actions');
  const target = primaryTarget(pending);
  const approve = button('Approve', 'check', 'btn btn-primary');
  approve.disabled = !target || state.inFlight;
  approve.addEventListener('click', async () => { await sendConfirmation('approve', target.type, target.id); closeModal(); });
  const edit = button('Send edit', 'edit', 'btn btn-secondary');
  edit.disabled = !target || state.inFlight;
  edit.addEventListener('click', async () => {
    const instruction = ta.value.trim();
    if (!instruction) { showToast('Add an edit instruction first.', 'error'); ta.focus(); return; }
    await sendConfirmation('edit', target.type, target.id, instruction);
    closeModal();
  });
  const reject = button('Reject', 'x', 'btn btn-danger');
  reject.disabled = !target || state.inFlight;
  reject.addEventListener('click', () => confirmReject(target));
  actions.append(approve, edit, reject);
  modal.appendChild(actions);

  root.append(backdrop, modal);
  if (focusEdit) ta.focus();
}

function confirmReject(target) {
  const root = els['modal-root'];
  const wrap = el('div', 'modal-backdrop');
  const card = el('section', 'modal panel');
  card.style.maxWidth = '480px'; card.style.top = '20vh'; card.style.bottom = 'auto'; card.style.right = '50%'; card.style.transform = 'translateX(50%)';
  card.setAttribute('role', 'dialog'); card.setAttribute('aria-modal', 'true');
  card.append(el('h2', '', 'Reject this artifact?'), el('p', 'muted', 'This sends a rejection decision through the gateway. You can continue the chat afterward.'));
  const actions = el('div', 'confirmation-actions');
  const cancel = button('Cancel', 'x', 'btn btn-secondary'); cancel.addEventListener('click', () => { root.innerHTML = ''; if (state.pendingConfirmation) openConfirmationModal(state.pendingConfirmation); });
  const reject = button('Reject', 'alert', 'btn btn-danger');
  reject.addEventListener('click', async () => { root.innerHTML = ''; await sendConfirmation('reject', target.type, target.id); });
  actions.append(cancel, reject); card.appendChild(actions);
  root.innerHTML = ''; root.append(wrap, card);
}
function closeModal() { els['modal-root'].innerHTML = ''; }
function button(label, iconName, cls) {
  const b = document.createElement('button'); b.type = 'button'; b.className = cls;
  if (iconName) b.appendChild(icon(iconName));
  if (label) { const s = document.createElement('span'); s.textContent = label; b.appendChild(s); }
  return b;
}

function onComposerInput() { autoResizeComposer(); updateSendState(); }
function autoResizeComposer() {
  const ta = els['composer-input'];
  ta.style.height = 'auto';
  ta.style.height = Math.min(180, ta.scrollHeight) + 'px';
}
function updateSendState() {
  els['send-btn'].disabled = state.inFlight || !els['composer-input'].value.trim();
}
function onComposerKeydown(e) {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault();
    if (!els['send-btn'].disabled) els['composer-form'].requestSubmit();
  }
  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
    e.preventDefault();
    if (!els['send-btn'].disabled) els['composer-form'].requestSubmit();
  }
}

function setInFlight(v, btn = null, label = null, iconName = null) {
  state.inFlight = v;
  updateSendState();
  const buttons = [els['send-btn'], els['login-submit'], els['refresh-status'], els['logout-btn']].filter(Boolean);
  buttons.forEach(b => { if (b !== btn) b.disabled = v && b !== els['refresh-status'] ? true : b.disabled; });
  if (btn) {
    btn.disabled = v ? true : (btn === els['send-btn'] ? !els['composer-input'].value.trim() : false);
    if (label) {
      btn.innerHTML = '';
      if (v) { const sp = icon('spinner'); sp.classList.add('spin'); btn.append(sp); }
      else if (iconName) btn.append(icon(iconName));
      const s = document.createElement('span'); s.textContent = label; btn.appendChild(s);
    }
  }
  if (v) els['composer-input'].setAttribute('aria-busy', 'true');
  else els['composer-input'].removeAttribute('aria-busy');
}

function setComposerStatusTyping(on) {
  els['composer-status'].innerHTML = '';
  if (!on) return;
  const wrap = el('span', 'typing');
  const dots = el('span', 'typing-dots');
  dots.append(el('span'), el('span'), el('span'));
  wrap.append(dots, document.createTextNode('Working...'));
  els['composer-status'].appendChild(wrap);
}

async function api(url, opts = {}) {
  const init = { method: opts.method || 'GET', credentials: 'same-origin', headers: { 'Accept': 'application/json' } };
  if (opts.body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(opts.body); }
  const res = await fetch(url, init);
  const text = await res.text();
  let data = {};
  try { data = text ? JSON.parse(text) : {}; } catch { data = { status: 'error', error: 'Invalid server response.' }; }
  return data;
}

function onDocumentClick(e) {
  const copyBtn = e.target.closest('[data-copy]');
  if (copyBtn) { navigator.clipboard?.writeText(copyBtn.dataset.copy).then(() => showToast('Copied.', 'success')).catch(() => {}); return; }
  const retry = e.target.closest('[data-retry]');
  if (retry) { const msg = retry.dataset.retry; retry.remove(); addMessage({ role: 'user', content: msg }); sendChat(msg); }
}

function toggleDrawer(id, open) {
  const el = els[id];
  const isOpen = open ?? !el.classList.contains('open');
  closeDrawers();
  if (isOpen) {
    el.classList.add('open');
    els['drawer-backdrop'].hidden = false;
    const toggle = id === 'sidebar' ? els['sidebar-toggle'] : els['details-toggle'];
    toggle?.setAttribute('aria-expanded', 'true');
  }
}
function closeDrawers() {
  els['sidebar'].classList.remove('open');
  els['details-panel'].classList.remove('open');
  els['drawer-backdrop'].hidden = true;
  els['sidebar-toggle']?.setAttribute('aria-expanded', 'false');
  els['details-toggle']?.setAttribute('aria-expanded', 'false');
}

function showToast(message, kind = 'info') {
  const t = el('div', `toast ${kind}`, textOr(message));
  els['toast-region'].appendChild(t);
  setTimeout(() => { t.remove(); }, 3500);
}

function persistUiPrefs() {
  try {
    const prefs = { filter: state.filter, lastContext: state.context };
    localStorage.setItem(STORAGE_KEY, JSON.stringify(prefs));
    const history = JSON.parse(localStorage.getItem(STORAGE_KEY + ':history') || '[]');
    const entry = { at: new Date().toISOString(), title: state.messages.find(m => m.role === 'user')?.content?.slice(0, 48) || 'Conversation', context: state.context };
    history.unshift(entry);
    localStorage.setItem(STORAGE_KEY + ':history', JSON.stringify(history.slice(0, 8)));
  } catch {}
}
function restoreUiPrefs() {
  try {
    const prefs = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
    if (prefs.filter) { state.filter = prefs.filter; const r = document.querySelector(`input[name="filter"][value="${CSS.escape(prefs.filter)}"]`); if (r) r.checked = true; }
  } catch {}
}
function saveConversation() { persistUiPrefs(); renderConversationList(); }
function renderConversationList() {
  const root = els['conversation-list'];
  let items = [];
  try { items = JSON.parse(localStorage.getItem(STORAGE_KEY + ':history') || '[]'); } catch {}
  root.innerHTML = '';
  if (!items.length) { root.innerHTML = '<div class="empty-state">No local conversations yet.</div>'; return; }
  for (const item of items) {
    const b = document.createElement('button'); b.type = 'button'; b.className = 'conversation-item';
    b.addEventListener('click', () => { showToast('Local history is display-only in this thin client.', 'info'); });
    const title = el('span', 'title', item.title || 'Conversation');
    const meta = el('span', 'meta', new Date(item.at).toLocaleString());
    b.append(title, meta); root.appendChild(b);
  }
}

init();
