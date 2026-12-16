const el = id => document.getElementById(id);
const runloom = {
  content:'id_timestamp_body', encoding:'hex', header:'Webhook-Signature', prefix:'sha256=',
  eventHeader:'Webhook-Id', timeHeader:'Webhook-Timestamp', tolerance:5
};
const generic = {content:'body', encoding:'hex', header:'X-Signature-256', prefix:'sha256='};
const controls = {content:'contentMode', encoding:'encoding', header:'signatureHeader', prefix:'prefix',
  eventHeader:'eventHeader', timeHeader:'timeHeader', tolerance:'tolerance'};
const bytes = text => new TextEncoder().encode(text);

export function preset(options) {
  const matches = expected => Object.entries(expected).every(([k,v]) => options[k] === v);
  return matches(runloom) ? 'Runloom' : matches(generic) ? 'Hooklens default' : 'Custom';
}

export function readSigning() {
  const data = {};
  for (const [k,id] of Object.entries(controls)) {
    if (!el(id).disabled) data[k] = k === 'tolerance' ? Number(el(id).value) : el(id).value;
  }
  return data;
}

function signedText(options, id, timestamp, body) {
  const prefix = options.content === 'id_timestamp_body' ? id + '.' : '';
  return prefix + (options.content === 'body' ? '' : timestamp + '.') + body;
}

async function digest(options, secret, message) {
  const key = await crypto.subtle.importKey('raw', bytes(secret), {name:'HMAC',hash:'SHA-256'}, false, ['sign']);
  const mac = new Uint8Array(await crypto.subtle.sign('HMAC',key,bytes(message)));
  if (options.encoding === 'base64') return btoa(String.fromCharCode(...mac));
  return Array.from(mac,b=>b.toString(16).padStart(2,'0')).join('');
}

export async function testHeaders(options, secret, body) {
  if (!crypto.subtle) throw Error('HMAC tests require HTTPS or localhost.');
  const id = crypto.randomUUID(), stamp = String(Math.floor(Date.now()/1000));
  const headers = {};
  if (options.content === 'id_timestamp_body') headers[options.eventHeader] = id;
  if (options.content !== 'body') headers[options.timeHeader] = stamp;
  headers[options.header] = options.prefix + await digest(options,secret,signedText(options,id,stamp,body));
  return headers;
}

function highlight(node, name, value) {
  const span = document.createElement('em');
  span.textContent = name;
  node.replaceChildren(span, value);
}

let sequence = 0;
async function refresh() {
  const version = ++sequence;
  const full = el('contentMode').value === 'id_timestamp_body';
  const timed = el('contentMode').value !== 'body';
  el('eventLabel').hidden = el('eventHeader').disabled = !full;
  el('meta').hidden = el('timeHeader').disabled = el('tolerance').disabled = !timed;
  el('summary').textContent = full ? 'Event ID and timestamp' : 'Timestamp';
  const o = readSigning();
  el('window').textContent = o.tolerance + ' min tolerance';
  el('hint').textContent = preset(o) === 'Runloom' ?
    'Paste the complete Runloom signing key, including whsec_.' : 'Use the same signing key as the sender.';
  el('rule').textContent = timed ?
    'Reject requests more than ' + o.tolerance + ' min from the receiver’s clock.' :
    'Only the body is signed. Hooklens cannot verify the event ID or timestamp.';
  const body = '{"amount":500}';
  const input = signedText(o,'evt_123','1797465600',body);
  highlight(el('example'),input.slice(0,-body.length),body);
  let value = o.encoding === 'hex' ? '<hex digest>' : '<Base64 digest>';
  if (crypto.subtle) {
    // The example never reads the entered signing secret.
    const hash = await digest(o,'sample-key-for-preview-only',input);
    value = hash.slice(0,18)+'…'+hash.slice(-8);
  }
  if (version === sequence) highlight(el('exampleSig'),o.header+': ',o.prefix+value);
}

function load(options) {
  for (const [k,id] of Object.entries(controls)) el(id).value = options[k] ?? runloom[k];
  el('meta').open = false;
  refresh();
}

export function setupSigning(enabled, options, testing) {
  el('presets').hidden = el('signing').hidden = !enabled;
  el('signing').disabled = el('preset').disabled = !enabled || testing;
  if (!enabled) return;
  const o = options || generic;
  el('preset').value = preset(o) === 'Runloom' ? 'runloom' : preset(o) === 'Custom' ? 'custom' : 'generic';
  load(o);
}

el('preset').onchange = () => {
  if (el('preset').value !== 'custom') load(el('preset').value === 'generic' ? generic : runloom);
};
el('signing').oninput = () => { el('preset').value='custom'; refresh(); };
el('meta').addEventListener('invalid',() => {el('meta').open=true;},true);

const outcomes = {
  verified:['Signature verified','The signature matches the signed content.'],
  missing_signature:['Missing signature header','Check the header name in the sender’s settings.'],
  duplicate_signature:['Duplicate signature header','Send exactly one signature header.'],
  invalid_id:['Missing or invalid event ID','Send a single event ID in the configured header.'],
  invalid_timestamp:['Missing or invalid timestamp','Send one Unix timestamp in seconds.'],
  outside_window:['Timestamp outside the allowed window','Check the sender’s clock and the configured tolerance.'],
  mismatch:['Signature mismatch','Check the shared key, signed content, prefix and encoding against the sender’s settings.']
};
export function statusIcon(result) {
  const ok = result === 'verified';
  const icon = document.createElementNS('http://www.w3.org/2000/svg','svg');
  icon.setAttribute('viewBox','0 0 24 24');
  icon.classList.add(ok ? 'ok' : 'fail');
  icon.innerHTML = ok ? '<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>' :
    '<circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 3v.1"/>';
  return icon;
}

function row(name, value, mono=false) {
  const line=document.createElement('div'), dt=document.createElement('dt'), dd=document.createElement('dd');
  dt.textContent=name;
  dd.textContent=value;
  if (mono) dd.className='mono';
  line.append(dt,dd);
  el('facts').append(line);
}

export function showVerification(event, body) {
  const report=event.verification;
  el('verdict').hidden=el('signature').hidden=!report;
  if (!report) return;
  const {result, signing:o, eventId, timestamp}=report;
  const ok=result==='verified';
  el('verdict').replaceChildren(statusIcon(result),ok?'Verified':'Rejected · 401');
  el('verdict').classList.toggle('fail',!ok);
  el('result').classList.toggle('fail',!ok);
  el('result').querySelector('svg')?.remove();
  el('result').prepend(statusIcon(result));
  [el('resultTitle').textContent,el('reason').textContent]=outcomes[result];
  el('facts').replaceChildren();
  row('Verification preset',preset(o));
  row('Algorithm','HMAC-SHA256 · '+(o.encoding==='hex'?'Hex':'Base64'));
  row('Signature header',o.header,true);
  if (eventId) row('Event ID',eventId,true);
  if (timestamp) {
    const delta=Math.floor(Date.parse(event.Time)/1000)-Number(timestamp);
    row('Timestamp',Math.abs(delta)+' s '+(delta<0?'ahead':'old')+' · '+o.tolerance+' min tolerance');
  }
  el('successInfo').hidden=!ok;
  if (ok) {
    const prefix=signedText(o,eventId,timestamp,'');
    highlight(el('signed'),prefix,body);
  } else {
    el('signed').replaceChildren();
    row('Expected content',({body:'Body only',timestamp_body:'Timestamp + body',id_timestamp_body:'Event ID + timestamp + body'})[o.content]);
    row('Expected prefix',o.prefix||'None',true);
    if (o.tolerance) row('Timestamp tolerance',o.tolerance+' min');
  }
  el('message').textContent=ok?'The signing secret and signature are hidden.':'The rejected request’s body and headers were discarded.';
}
