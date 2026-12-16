import {preset, readSigning, setupSigning, showVerification, statusIcon, testHeaders} from './signing.js';

const el = id => document.getElementById(id);
const newKey = () => Array.from(crypto.getRandomValues(new Uint8Array(16)),
  byte => byte.toString(16).padStart(2, '0')).join('');
// Keep the original inbox when upgrading an existing browser.
const first = localStorage.hooklens ||= localStorage.hookglow || newKey();
let keys = [first, ...JSON.parse(localStorage.extraHooks || '[]')].slice(0, 8);
let key = keys.includes(localStorage.activeHook) ? localStorage.activeHook : first;
let names = Object.fromEntries(keys.map((id, i) => [id, 'Hook ' + (i + 1)]));
Object.assign(names, JSON.parse(localStorage.hookNames || '{}'));
let archive, live;
let mode, signing, current, selected, previous, timer;
let tab = 'body';
const tabs = ['body', 'headers', 'query', 'raw', 'signature'];

function notify(message) {
  clearTimeout(timer);
  el('notice').textContent = message;
  el('notice').hidden = false;
  timer = setTimeout(() => el('notice').hidden = true, 2500);
}

async function api(path = '', method = 'GET', data, inboxKey = key) {
  const response = await fetch('/api' + path, {method, headers: {'X-Inbox-Key': inboxKey, 'Content-Type':'application/json'}, body:JSON.stringify(data)});
  if (!response.ok) throw Error(await response.text());
  if (method === 'GET') return response.json();
}

function show() {
  if (!current) return;
  const rejected = current.verification && current.result !== 'verified';
  if (rejected) tab = 'signature';
  if (!current.verification && tab === 'signature') tab = 'body';
  for (const id of tabs) {
    el(id).setAttribute('aria-pressed', id === tab);
    el(id).disabled = !!rejected && id !== 'signature';
  }
  el('verification').hidden = tab !== 'signature';
  el('content').hidden = tab === 'signature';
  let output = current.text ?? new TextDecoder().decode(Uint8Array.from(atob(current.Body || ''), c => c.charCodeAt(0)));
  showVerification(current,output);
  if (tab === 'signature') {
    el('content').replaceChildren();
    return;
  }
  if (tab === 'body') {
    try {
      output = JSON.stringify(JSON.parse(output), null, 2);
      // Highlight short JSON payloads without parsing untrusted text as HTML.
      if (output.length < 32000) {
        const fragment = document.createDocumentFragment();
        for (const line of output.split('\n')) {
          const match = line.match(/^( +"(.*?)": )(.*)$/);
          if (match) {
            const label = document.createElement('span');
            label.className = 'json-key';
            label.textContent = match[1];
            fragment.append(label, match[3], '\n');
          } else fragment.append(line, '\n');
        }
        el('content').replaceChildren(fragment);
        return;
      }
    } catch { /* Plain text */ }
  }
  if (tab === 'headers') {
    output = Object.entries(current.Headers).map(([k,v]) => k + ': ' + v.join(', ')).join('\n');
  }
  if (tab === 'query') {
    const params = new URL(current.URL, location.origin).searchParams;
    output = Array.from(params, ([k,v]) => k + ' = ' + v).join('\n');
  }
  el('content').textContent = output || (tab === 'query' ? 'No query parameters' : 'Empty body');
}

async function select(id) {
  selected = id;
  for (const button of el('list').children) button.setAttribute('aria-pressed', button.id === id);
  el('detail').hidden = true;
  el('empty').hidden = !!id;
  if (!id) return;
  try {
    const saved = archive?.[key].requests[Number(id)];
    const event = saved ? {
      Method:saved.method, Time:saved.time, Size:saved.size, URL:saved.url,
      Headers:saved.headers, Body:saved.body, text:saved.bodyEncoding === 'utf-8' ? saved.body : undefined
    } : await api('/' + id);
    if (id !== selected) return;
    current = event;
    el('method').textContent = event.Method;
    el('time').textContent = new Date(event.Time).toLocaleString() + (event.URL ? ' · ' + event.Size + ' B' : '');
    el('path').textContent = event.URL || new URL(el('url').value, location.origin).pathname;
    el('detail').hidden = false;
    show();
  } catch {
    if (selected === id) {
      previous = undefined;
      notify('Could not load request. Retrying…');
    }
  }
}

let revision = 0;
async function refresh() {
  const version = ++revision;
  if (archive) {
    el('status').textContent = 'Archive';
    el('url').value = archive[key].endpoint;
    el('copy').disabled = false;
    return renderEvents(archive[key].requests.map((r,i) => ({
      ID:String(i), Method:r.method, Time:r.time, Size:r.size
    })));
  }
  try {
    const {endpoint, events, rejected = [], auth, signing: options} = await api();
    if (version !== revision) return;
    mode = auth;
    signing = mode === 'hmac' ? options : undefined;
    el('mode').textContent = el('type').querySelector('option[value="' + mode + '"]').textContent;
    if (signing) el('mode').textContent += ' · ' + preset(signing);
    el('auth').disabled = false;
    el('status').textContent = 'Listening';
    el('url').value = location.origin + endpoint;
    el('copy').disabled = el('send').disabled = false;
    renderEvents([...events, ...rejected].sort((a,b) => Date.parse(b.Time) - Date.parse(a.Time)));
  } catch {
    if (version === revision) el('status').textContent = 'Reconnecting';
  }
}

function renderEvents(events) {
  const signature = events.map(e => e.ID).join(',');
  if (previous === signature) return;
  previous = signature;
  el('count').textContent = events.length;
  el('clear').disabled = !events.length;
  el('list').replaceChildren(...events.map(event => {
    const button = document.createElement('button');
    button.id = event.ID;
    const method = document.createElement('b');
    method.textContent = event.Method;
    const size = document.createElement('span');
    size.textContent = event.result && event.result !== 'verified' ? '401' : event.Size + ' B';
    button.append(method, new Date(event.Time).toLocaleTimeString(), size);
    if (event.result) {
      button.append(statusIcon(event.result));
      button.title = event.result === 'verified' ? 'Signature verified' : 'Signature rejected';
    }
    button.onclick = () => select(event.ID);
    return button;
  }));
  select(events.some(e => e.ID === selected) ? selected : events[0]?.ID);
}

for (const id of tabs) el(id).onclick = () => { tab = id; show(); };
el('verdict').onclick = () => { tab = 'signature'; show(); };
el('review').onclick = () => settings();
el('copy').onclick = async () => {
  try {
    await navigator.clipboard.writeText(el('url').value);
    notify('URL copied');
  } catch {
    el('url').select();
    notify('URL selected. Press Ctrl+C or ⌘C to copy.');
  }
};
el('clear').onclick = async () => {
  if (!confirm('Clear all requests in this inbox?')) return;
  try { await api('', 'DELETE'); refresh(); } catch { notify('Clear failed'); }
};
async function poll() {
  if (!archive) await refresh();
  setTimeout(poll, 1500);
}

function theme(value) {
  document.documentElement.dataset.theme = value;
  const label = value === 'dark' ? 'Switch to light mode' : 'Switch to dark mode';
  el('theme').title = label;
  el('theme').setAttribute('aria-label', label);
}
theme(localStorage.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'));
el('theme').onclick = () => {
  localStorage.theme = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
  theme(localStorage.theme);
};

function activate(next) {
  key = next;
  if (!archive) localStorage.activeHook = key;
  current = selected = previous = mode = signing = undefined;
  el('status').textContent = 'Connecting';
  el('mode').textContent = '…';
  el('count').textContent = '0';
  el('url').value = '';
  el('list').replaceChildren();
  el('clear').disabled = el('copy').disabled = el('send').disabled = el('auth').disabled = true;
  select();
  renderTabs();
  refresh();
}

function renderTabs() {
  el('hooks').replaceChildren(...keys.map(id => {
    const group = document.createElement('div');
    group.className = id === key ? 'hook active' : 'hook';
    const button = document.createElement('button');
    const label = document.createElement('span');
    label.textContent = button.title = names[id];
    button.append(label);
    button.setAttribute('aria-pressed', id === key);
    button.onclick = () => { if (id !== key) activate(id); };
    button.ondblclick = editTab;
    group.append(button);
    if (id === key) {
      const edit = document.createElement('button');
      edit.className = 'edit';
      edit.title = 'Rename tab';
      edit.setAttribute('aria-label', edit.title);
      edit.innerHTML = '<svg viewBox="0 0 24 24"><path d="m4 16 13-13 4 4-13 13-5 1ZM14 6l4 4"/></svg>';
      edit.onclick = editTab;
      const close = document.createElement('button');
      close.className = 'close';
      close.title = 'Close tab';
      close.setAttribute('aria-label', close.title);
      close.innerHTML = '<svg viewBox="0 0 24 24"><path d="m6 6 12 12M6 18 18 6"/></svg>';
      close.onclick = closeTab;
      group.append(edit, close);
    }
    return group;
  }));
  el('hooks').children[keys.indexOf(key)].scrollIntoView({block:'nearest', inline:'nearest'});
  el('add').disabled = keys.length >= 8;
  el('add').title = keys.length >= 8 ? 'Maximum of 8 webhooks' : 'Add webhook';
  el('restore').hidden = !!archive || !localStorage.closedHook || keys.length >= 8;
}

function saveTabs() {
  if (archive) return;
  localStorage.hooklens = keys[0];
  localStorage.extraHooks = JSON.stringify(keys.slice(1));
  localStorage.hookNames = JSON.stringify(names);
}

function addTab() {
  let n = 1;
  while (Object.values(names).includes('Hook ' + n)) n++;
  const id = newKey();
  keys.push(id);
  names[id] = 'Hook ' + n;
  return id;
}
el('add').onclick = () => {
  if (keys.length >= 8 || archive) return;
  const id = addTab();
  saveTabs();
  activate(id);
};
function editTab() {
  el('name').value = names[key];
  el('edit').showModal();
  el('name').select();
}
el('dismiss').onclick = () => el('edit').close();
el('rename').onsubmit = event => {
  event.preventDefault();
  const value = el('name').value.trim();
  if (!value) {
    el('name').value = '';
    el('name').reportValidity();
    return;
  }
  names[key] = value;
  saveTabs();
  renderTabs();
  el('edit').close();
};
function closeTab() {
  if (!archive) {
    localStorage.closedHook = JSON.stringify({id:key, name:names[key]});
    credentials.delete(key);
  }
  const index = keys.indexOf(key);
  keys.splice(index, 1);
  delete names[key];
  if (!keys.length) {
    if (archive) return backToLive();
    addTab();
  }
  saveTabs();
  activate(keys[index] || keys.at(-1));
  if (!archive) notify('Tab closed. Its URL still accepts requests.');
}
el('restore').onclick = () => {
  if (archive || keys.length >= 8 || !localStorage.closedHook) return;
  const {id, name} = JSON.parse(localStorage.closedHook);
  localStorage.removeItem('closedHook');
  if (!keys.includes(id)) {
    keys.push(id);
    names[id] = name;
    saveTabs();
  }
  activate(id);
};
const methods = {
  none: ['', 'Anyone with this URL can send requests.'],
  basic: ['Password', 'Send the username and password using HTTP Basic authentication.'],
  bearer: ['Token', 'Send Authorization: Bearer <token>.'],
  'api-key': ['API key', 'Send the key in the X-API-Key header.'],
  hmac: ['Signing secret', 'Sign the raw body with HMAC-SHA256. Send X-Signature-256: sha256=<lowercase hex>.']
};
const credentials = new Map(); // Only retained until reload, for Send test.
let testing;
function fields() {
  const type = el('type').value;
  el('userField').hidden = el('user').disabled = type !== 'basic';
  el('secretField').hidden = el('secret').disabled = type === 'none';
  el('secret').value = el('user').value = el('error').textContent = '';
  [el('secretName').textContent, el('hint').textContent] = methods[type];
  setupSigning(type === 'hmac',signing,testing);
}
function settings(test = false) {
  testing = test;
  el('title').textContent = test ? 'Authenticate test request' : names[key] + ' authentication';
  el('type').disabled = test;
  el('type').value = mode;
  el('save').textContent = test ? 'Send test' : 'Save';
  fields();
  el('settings').showModal();
  el('settings').querySelector('.fields').scrollTop = 0;
}
el('auth').onclick = () => settings();
el('type').onchange = fields;
el('exit').onclick = el('cancel').onclick = () => el('settings').close();
el('settings').onclose = () => el('form').reset();
el('settings').oncancel = event => { if (el('save').disabled) event.preventDefault(); };
el('form').onsubmit = async event => {
  event.preventDefault();
  const data = {mode:el('type').value, username:el('user').value, secret:el('secret').value};
  if (data.mode === 'hmac') data.signing = readSigning();
  el('save').disabled = el('cancel').disabled = el('exit').disabled = true;
  try {
    if (testing) await sendTest(data);
    else {
      await api('/auth', 'PUT', data);
      notify('Authentication saved');
    }
    credentials.set(key, data);
    el('settings').close();
    refresh();
  } catch (error) {
    el('error').textContent = error.message;
  } finally {
    el('save').disabled = el('cancel').disabled = el('exit').disabled = false;
  }
};

async function sendTest({mode, username, secret, signing: options}) {
  const target = key;
  const url = el('url').value;
  const headers = {'Content-Type':'application/json'};
  const body = JSON.stringify({event:'order.created', order:{id:'HL-2048', total:49, currency:'USD'}});
  if (mode === 'basic') headers.Authorization = 'Basic ' + btoa(String.fromCharCode(...bytes(username + ':' + secret)));
  if (mode === 'bearer') headers.Authorization = 'Bearer ' + secret;
  if (mode === 'api-key') headers['X-API-Key'] = secret;
  if (mode === 'hmac') Object.assign(headers, await testHeaders(options, secret, body));
  const response = await fetch(url + '?source=hooklens', {method:'POST', headers, body, redirect:'error'});
  if (response.status === 401) {
    credentials.delete(target);
    throw Error('Authentication failed. Check your credentials.');
  }
  if (!response.ok) throw Error('Test request failed');
  if (target === key) {
    selected = previous = undefined;
    refresh();
  }
}
el('send').onclick = async () => {
  const data = credentials.get(key);
  if (mode !== 'none' && data?.mode !== mode) return settings(true);
  try { await sendTest(mode === 'none' ? {mode} : {...data,signing}); }
  catch (error) { notify(error.message); }
};
// Imported data is read-only. Use local indices for selection, never imported
// IDs as DOM IDs or request paths. Ignore unknown fields when re-exporting.
function parseArchive(text) {
  const {hooks} = JSON.parse(text);
  if (!Array.isArray(hooks) || !hooks.length || hooks.length > 8) throw Error();
  const string = value => typeof value === 'string';
  return hooks.map(({name, endpoint, requests}) => {
    if (!string(name) || !name.trim() || name.length > 40 || !string(endpoint) ||
        !/^https?:$/.test(new URL(endpoint).protocol) || !Array.isArray(requests)) throw Error();
    return {name, endpoint, requests:requests.map(request => {
      const {id, time, method, url, headers, size, bodyEncoding, body} = request;
      if (![id,time,method,url,body].every(string) || !Number.isFinite(Date.parse(time)) ||
          !Number.isSafeInteger(size) || size < 0 || !headers || Array.isArray(headers) ||
          typeof headers !== 'object' || !Object.values(headers).every(v => Array.isArray(v) && v.every(string))) throw Error();
      new URL(url, location.origin);
      if (bodyEncoding === 'base64') atob(body);
      else if (bodyEncoding !== 'utf-8') throw Error();
      return {id,time,method,url,headers,size,bodyEncoding,body};
    })};
  });
}
function archiveView(open) {
  el('notice').hidden = true;
  for (const id of ['auth','send','add','clear','import']) el(id).hidden = open;
  el('back').hidden = !open;
  document.querySelector('label[for=url]').textContent = open ? 'Original webhook URL' : 'Webhook URL';
  el('empty').querySelector('h1').textContent = open ? 'No archived requests' : 'Waiting for a webhook';
  el('empty').querySelector('p').hidden = open;
  document.querySelector('footer').textContent = open ?
    'Local archive · Export to keep changes before leaving this view.' :
    'In memory only · The server keeps the latest 100 requests across all inboxes.';
  activate(key);
}
function backToLive() {
  ({keys, names, key} = live);
  archive = live = undefined;
  archiveView(false);
}
el('back').onclick = backToLive;
el('import').onclick = () => el('file').click();
el('file').onchange = async () => {
  const file = el('file').files[0];
  if (!file) return;
  el('file').value = '';
  el('import').disabled = true;
  try {
    const data = parseArchive(await file.text());
    if (document.querySelector('dialog[open]')) return notify('Close the dialog and import again.');
    live = {keys, names, key};
    archive = data;
    keys = data.map((_, i) => String(i));
    names = Object.fromEntries(keys.map(id => [id, data[id].name]));
    key = keys[0];
    archiveView(true);
  } catch {
    notify('Could not open file. Choose a Hooklens JSON export with 1–8 tabs.');
  } finally {
    el('import').disabled = false;
  }
};

function download(hooks, exportedAt) {
  const file = new Blob([JSON.stringify({exportedAt, hooks}, null, 2)], {type:'application/json'});
  const link = document.createElement('a');
  link.href = URL.createObjectURL(file);
  link.download = 'hooklens-' + exportedAt.replaceAll(':','-') + '.json';
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60000);
  notify('Exported ' + hooks.length + (hooks.length === 1 ? ' tab' : ' tabs'));
}


// Snapshot all lists before fetching details. Never fall back to the active
// tab's key if the user switches inboxes while a download is in progress.
el('export').onclick = async () => {
  const button = el('export');
  button.disabled = true;
  button.querySelector('span').textContent = 'Exporting…';
  try {
    const snapshot = keys.slice();
    const labels = snapshot.map(id => names[id]);
    const exportedAt = new Date().toISOString();
    if (archive) return download(keys.map(id => ({...archive[id], name:names[id]})), exportedAt);
    const lists = await Promise.all(snapshot.map(id => api('', 'GET', undefined, id)));
    const hooks = [];
    const decoder = new TextDecoder('utf-8', {fatal:true, ignoreBOM:true});
    for (const [i, {endpoint, events}] of lists.entries()) {
      const requests = [];
      for (const {ID} of events) {
        const event = await api('/' + ID, 'GET', undefined, snapshot[i]);
        let body = event.Body || '';
        let bodyEncoding = 'utf-8';
        const bytes = Uint8Array.from(atob(body), c => c.charCodeAt(0));
        try { body = decoder.decode(bytes); }
        catch { bodyEncoding = 'base64'; }
        requests.push({
          id: ID, time: event.Time, method: event.Method, url: event.URL,
          headers: event.Headers, size: event.Size, bodyEncoding, body
        });
      }
      hooks.push({name:labels[i], endpoint:location.origin + endpoint, requests});
    }
    download(hooks, exportedAt);
  } catch {
    notify('Could not export all requests. Refresh and try again.');
  } finally {
    button.disabled = false;
    button.querySelector('span').textContent = 'Export all';
  }
};

activate(key);
setTimeout(poll, 1500);
