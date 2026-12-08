// the dashboard's message card: the text, the optional window, and the one send that
// posts them. The card says what the server answered — the send confirmed, or the
// send refused — and a refusal leaves the text standing for the correction.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import { STATUS_REFRESH_DELAY } from '../domain/dashboard-status.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-dashboard.js';

import { findAll } from './dom-shim.js';
import { holdRefreshInterval } from './refresh-clock.js';

// the section's own refresh schedule is held so it cannot poll under the test
holdRefreshInterval(STATUS_REFRESH_DELAY);

const STATUS = {
  server: {
    version: '8.0.0',
    docker: false,
    startedAt: '2026-10-17T06:31:03Z',
    now: '2026-10-17T08:45:11Z',
    uptimeSeconds: 8048,
    baseDir: '/data/rdio',
    databaseBytes: 4831838208,
    databaseKnown: true,
  },
  live: { listeners: 3, administratorSessions: 1, dirwatchersRunning: 2, heldCalls: 2, audioConversion: true, audioProbe: true },
  activity: {
    windowStart: '2026-10-16T08:00:00Z',
    windowEnd: '2026-10-17T08:00:00Z',
    callsToday: 214,
    callsLastHour: 37,
    lastCallAt: '2026-10-17T08:44:02Z',
    hours: Array.from({ length: 24 }, (_, index) => ({
      start: new Date(Date.parse('2026-10-16T08:00:00Z') + index * 3600000).toISOString(),
      count: index === 21 ? 9 : index === 23 ? 37 : 0,
    })),
    busiest: [],
    recent: [],
  },
  logs: {
    windowStart: '2026-10-16T08:45:11Z',
    errors: 3,
    warnings: 11,
    sources: [],
  },
};

const CONFIG = {
  access: [],
  apikeys: [],
  dirwatch: [],
  downstreams: [],
  groups: [],
  options: {},
  systems: [],
};

// every request the page makes, and the answer the message endpoint gives
const calls = [];

let messageReply = { status: 200, body: { id: 7 } };

// a send the test holds open, to watch the controls wait for it
let gate = null;

globalThis.fetch = async (url, options) => {
  const call = {
    url,
    method: options?.method,
    body: options?.body === undefined ? undefined : JSON.parse(options.body),
  };

  calls.push(call);

  if (url === '/api/admin/message') {
    if (gate) {
      const held = gate;

      gate = null;

      return held;
    }

    return {
      status: messageReply.status,
      ok: messageReply.status >= 200 && messageReply.status < 300,
      async json() {
        return messageReply.body;
      },
    };
  }

  return {
    status: 200,
    ok: true,
    async json() {
      return structuredClone(STATUS);
    },
  };
};

// let the send's promise chain run to its end: every step of it is a microtask,
// so one turn of the clock is the whole chain
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

function openDashboard() {
  const context = getAdminContext();

  context.store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    config: structuredClone(CONFIG),
    todos: [],
    status: { snapshot: structuredClone(STATUS), failed: false, fetchedAt: STATUS.server.now },
  });

  const el = new (customElements.get('rdio-admin-dashboard'))();

  el.connectedCallback();

  return el;
}

function messageForm(el) {
  return findAll(el, (node) => node.tag === 'form' && node.classList?.contains('rdio-message-form'))[0] ?? null;
}

function field(el, selector) {
  return messageForm(el).querySelector(selector);
}

function submit(el) {
  messageForm(el).dispatchEvent({
    type: 'submit',
    preventDefault() {},
  });
}

function messageCalls() {
  return calls.filter((call) => call.url === '/api/admin/message');
}

function snackbar() {
  return document.querySelector('rdio-snackbar')?.textContent ?? '';
}

test('the card offers the text, the window, and one send action, each named', () => {
  const el = openDashboard();

  const form = messageForm(el);

  assert.ok(form, 'the dashboard carries no message form');

  assert.ok(field(el, 'textarea[name="text"]'), 'the message form carries no text field');

  const notBefore = field(el, 'input[name="notBefore"]');
  const notAfter = field(el, 'input[name="notAfter"]');

  assert.ok(notBefore, 'the message form carries no show-from field');
  assert.equal(notBefore.attributes?.type, 'datetime-local', 'the show-from field is not a datetime field');

  assert.ok(notAfter, 'the message form carries no show-until field');
  assert.equal(notAfter.attributes?.type, 'datetime-local', 'the show-until field is not a datetime field');

  const send = findAll(form, (node) => node.tag === 'button' && node.attributes?.type === 'submit')[0];

  assert.ok(send, 'the message form carries no send action');
  assert.equal(send.textContent.trim(), 'Send', 'the send action is not named Send');

  const labels = findAll(form, (node) => node.tag === 'label').map((node) => node.textContent.trim());

  assert.ok(labels.includes('Message'), 'the text field is named for nothing');
  assert.ok(labels.includes('Show from'), 'the show-from field is named for nothing');
  assert.ok(labels.includes('Show until'), 'the show-until field is named for nothing');
});

test('sending posts the text and says the message was sent', async () => {
  calls.length = 0;

  const el = openDashboard();

  field(el, 'textarea[name="text"]').value = 'Bridge closed for repairs tonight';

  submit(el);
  await settle();

  const sends = messageCalls();

  assert.equal(sends.length, 1, `the send reached the server ${sends.length} times, want once`);
  assert.equal(sends[0].method, 'POST', 'the send did not go as a POST');
  assert.deepEqual(sends[0].body, { text: 'Bridge closed for repairs tonight' }, 'the send did not carry the text and nothing else');

  assert.equal(snackbar(), 'Message sent to listeners', 'the send was not confirmed');

  assert.equal(field(el, 'textarea[name="text"]').value, '', 'a sent message was left in the field as if it were still to send');
});

test('a window the operator set travels as the UTC instants the fields name', async () => {
  calls.length = 0;

  const el = openDashboard();

  field(el, 'textarea[name="text"]').value = 'Nightly maintenance';
  field(el, 'input[name="notBefore"]').value = '2026-12-08T20:30';
  field(el, 'input[name="notAfter"]').value = '2026-12-09T02:00';

  submit(el);
  await settle();

  const sends = messageCalls();

  assert.equal(sends.length, 1, `the send reached the server ${sends.length} times, want once`);

  const { notBefore, notAfter } = sends[0].body ?? {};

  assert.equal(notBefore, new Date('2026-12-08T20:30').toISOString(), 'the show-from field did not travel as the instant it names');
  assert.equal(notAfter, new Date('2026-12-09T02:00').toISOString(), 'the show-until field did not travel as the instant it names');

  assert.match(notBefore ?? '', /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/, 'the show-from instant is not a UTC instant');
  assert.match(notAfter ?? '', /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/, 'the show-until instant is not a UTC instant');
});

test('a refusal is said, and the text stays for the correction', async () => {
  calls.length = 0;

  messageReply = { status: 400, body: null };

  const el = openDashboard();

  field(el, 'textarea[name="text"]').value = 'Bridge closed for repairs tonight';

  submit(el);
  await settle();

  assert.equal(messageCalls().length, 1, 'the refusal did not come from a send that went');
  assert.equal(snackbar(), 'The message was refused', 'the refusal was not said');

  assert.equal(field(el, 'textarea[name="text"]').value, 'Bridge closed for repairs tonight', 'a refused message was cleared instead of standing for the correction');

  const send = findAll(messageForm(el), (node) => node.tag === 'button')[0];

  assert.equal(send.disabled, false, 'the form stayed disabled after the refusal');

  messageReply = { status: 200, body: { id: 7 } };
});

test('while a send is in flight the controls wait, and no second send goes', async () => {
  calls.length = 0;

  let release;

  gate = new Promise((resolve) => {
    release = () => resolve({
      status: 200,
      ok: true,
      async json() {
        return { id: 7 };
      },
    });
  });

  const el = openDashboard();

  field(el, 'textarea[name="text"]').value = 'Bridge closed for repairs tonight';

  submit(el);
  await settle();

  const send = findAll(messageForm(el), (node) => node.tag === 'button')[0];

  assert.equal(send.disabled, true, 'the controls did not wait for the send in flight');

  submit(el);
  await settle();

  assert.equal(messageCalls().length, 1, 'a second send went while the first was still in flight');

  release();
  await settle();

  assert.equal(send.disabled, false, 'the controls did not come back after the send answered');
  assert.equal(snackbar(), 'Message sent to listeners', 'the held send was not confirmed when it answered');
});
