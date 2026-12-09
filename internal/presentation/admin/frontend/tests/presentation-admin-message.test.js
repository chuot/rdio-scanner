/*
 * *****************************************************************************
 * Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>
 * ****************************************************************************
 */

// the message section: the text, the optional window, and the one send that
// posts them. The section says what the server answered — the send confirmed, or
// the send refused — and a refusal leaves the text standing for the correction.
// The section also lists what the server holds: upcoming and past, each row
// carrying clone and delete.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/rdio-admin-message.js';

import { findAll } from './dom-shim.js';

// every request the page makes, and the answer the message endpoint gives
const calls = [];

let messageReply = { status: 200, body: { id: 7 } };

// the list the endpoint answers, and the delete's answer
let listReply = { status: 200, body: { messages: [] } };
let deleteReply = { status: 200, body: {} };

// a send the test holds open, to watch the controls wait for it
let gate = null;

// a delete the test holds open, to watch the row wait for the server
let deleteGate = null;

const reply = (answer) => ({
  status: answer.status,
  ok: answer.status >= 200 && answer.status < 300,
  async json() {
    return answer.body;
  },
});

globalThis.fetch = async (url, options) => {
  const call = {
    url,
    method: options?.method,
    body: options?.body === undefined ? undefined : JSON.parse(options.body),
  };

  calls.push(call);

  if (url === '/api/admin/message') {
    if (options?.method === 'GET') return reply(listReply);

    if (gate) {
      const held = gate;

      gate = null;

      return held;
    }

    return reply(messageReply);
  }

  if (/^\/api\/admin\/message\/\d+$/.test(url)) {
    if (deleteGate) {
      const held = deleteGate;

      deleteGate = null;

      return held;
    }

    return reply(deleteReply);
  }

  return {
    status: 200,
    ok: true,
    async json() {
      return {};
    },
  };
};

// let the send's promise chain run to its end: every step of it is a microtask,
// so one turn of the clock is the whole chain
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

function openMessage() {
  const el = new (customElements.get('rdio-admin-message'))();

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
  return calls.filter((call) => call.url === '/api/admin/message' && call.method === 'POST');
}

function listCalls() {
  return calls.filter((call) => call.url === '/api/admin/message' && call.method === 'GET');
}

function deleteCalls() {
  return calls.filter((call) => /^\/api\/admin\/message\/\d+$/.test(call.url));
}

// The server's list as the readings hand it: two immediates, one sent newest and
// one older; two scheduled that open soonest and later; and one scheduled whose
// window opened already. The instants sit hours from now, either side, so the
// groupings hold whenever the suite runs, and the list arrives the way the server
// sends it — newest send first, upcoming and past alike.
const HOUR = 3600 * 1000;

function listOfMessages() {
  const now = Date.now();

  return {
    messages: [
      { id: 2, text: 'soon', sentAt: new Date(now - HOUR).toISOString(), notBefore: new Date(now + HOUR).toISOString() },
      { id: 3, text: 'past newest', sentAt: new Date(now - 2 * HOUR).toISOString() },
      { id: 5, text: 'window opened', sentAt: new Date(now - 3 * HOUR).toISOString(), notBefore: new Date(now - HOUR).toISOString(), notAfter: new Date(now + HOUR).toISOString() },
      { id: 4, text: 'later', sentAt: new Date(now - 4 * HOUR).toISOString(), notBefore: new Date(now + 2 * HOUR).toISOString() },
      { id: 1, text: 'past oldest', sentAt: new Date(now - 5 * HOUR).toISOString() },
    ],
  };
}

// one group of the list: upcoming for the messages whose window has not opened,
// past for every other
function group(el, name) {
  return findAll(el, (node) => node.classList?.contains('message-group') && node.dataset.group === name)[0] ?? null;
}

// the rows one group holds, in the order the group shows them
function rowIds(el, name) {
  const held = group(el, name);

  return held ? findAll(held, (node) => node.classList?.contains('rdio-message-row')).map((node) => node.dataset.messageId) : [];
}

function row(el, messageId) {
  return findAll(el, (node) => node.classList?.contains('rdio-message-row') && node.dataset.messageId === String(messageId))[0] ?? null;
}

function button(held, label) {
  return findAll(held, (node) => node.tag === 'button' && node.getAttribute('aria-label') === label)[0] ?? null;
}

// the form's one send control: the submit button the action row carries
function sendControl(el) {
  return findAll(messageForm(el), (node) => node.tag === 'button' && node.attributes?.type === 'submit')[0] ?? null;
}

// the two icon buttons the other sections' rows carry: a material icon inside an
// rdio-icon-button, with the name on the aria-label for what screen readers say
function iconButtons(el) {
  return findAll(el, (node) => node.tag === 'button' && node.classList?.contains('rdio-icon-button'));
}

function press(node) {
  node.dispatchEvent({ type: 'click' });
}

function snackbar() {
  return document.querySelector('rdio-snackbar')?.textContent ?? '';
}

test('the section offers the text, the window, and one send action, each named', () => {
  const el = openMessage();

  const form = messageForm(el);

  assert.ok(form, 'the message section carries no message form');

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

// The control says whether there is anything to send: dark and disabled while the text
// field is empty, ready once it carries words, dark again when the words go. The
// textarea's own typing is what moves it.
test('the send control waits for the text — dark while the field is empty, ready once it carries words', () => {
  const el = openMessage();

  const send = sendControl(el);

  assert.ok(send, 'the message form carries no send control');
  assert.equal(send.disabled, true, 'the send control is ready with an empty text field');

  const text = field(el, 'textarea[name="text"]');

  text.value = 'Bridge closed for repairs tonight';
  text.dispatchEvent({ type: 'input' });

  assert.equal(send.disabled, false, 'the send control stayed dark with text to send');

  text.value = '';
  text.dispatchEvent({ type: 'input' });

  assert.equal(send.disabled, true, 'the send control lit with nothing to send');
});

// The control is the full-size button the other sections' actions carry, seated at the
// action row's right end: the row is the form's last group and nothing trails the
// button in it. The lit look is the sheet's own switched-on idiom, keyed to the
// control's readiness.
test('the send control is a full-size button at the right end of the action row', () => {
  const el = openMessage();

  const form = messageForm(el);
  const send = sendControl(el);

  assert.ok(send.classList?.contains('rdio-button'), 'the send control is not the full-size button');
  assert.equal(send.classList?.contains('rdio-button-mini'), false, 'the send control is still a mini button');

  const actions = send.parent;

  assert.ok(actions?.classList?.contains('actions'), 'the send control does not ride an action row');
  assert.equal(form.children.at(-1), actions, 'the action row does not sit at the form\'s right end');
  assert.equal(actions.children.at(-1), send, 'something trails the send control in its row');

  // the sheet is read as written: the row's own rule seats the control at its right end,
  // and the control's readiness rule gives it the switched-on fill — the accent with the
  // page's own colour as ink, the look the log chips and the dashboard's auto-refresh
  // already give a control that is on
  const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');
  const adminCss = readFileSync(join(stylesDir, 'admin.css'), 'utf8');

  assert.match(
    adminCss,
    /rdio-admin \.rdio-message-form \.actions\s*\{[^}]*justify-content:\s*flex-end/,
    "the stylesheet does not seat the send control at the action row's right end",
  );

  assert.match(
    adminCss,
    /rdio-admin \.rdio-message-form \.actions \.rdio-button:not\(:disabled\)\s*\{[^}]*background:\s*var\(--rdio-accent\)[^}]*color:\s*var\(--rdio-background\)/,
    'the stylesheet does not light the send control with the switched-on fill while it can send',
  );
});

// The row stands clear of the fields above it: the send control rides a row of its own below
// the window fields, and without space of its own the row's control sits against the fields'
// own margins. The row carries the space the dialog's action row carries — the same token,
// the same distance from what stands above it.
test('the action row stands clear of the fields above it', () => {
  const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');
  const adminCss = readFileSync(join(stylesDir, 'admin.css'), 'utf8');

  assert.match(
    adminCss,
    /rdio-admin \.rdio-message-form \.actions\s*\{[^}]*margin-top:\s*var\(--rdio-space-4\)/,
    "the stylesheet does not stand the action row clear of the fields above it",
  );
});

test('sending posts the text and says the message was sent', async () => {
  calls.length = 0;

  const el = openMessage();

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

  const el = openMessage();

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

  const el = openMessage();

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

  const el = openMessage();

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

  assert.equal(field(el, 'textarea[name="text"]').disabled, false, 'the controls did not come back after the send answered');
  assert.equal(send.disabled, true, 'the send control lit after the send cleared the text field');
  assert.equal(snackbar(), 'Message sent to listeners', 'the held send was not confirmed when it answered');
});

test('the section lists the messages the server holds in upcoming and past groups', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  assert.deepEqual(rowIds(el, 'upcoming'), ['2', '4'], 'the upcoming group does not hold the scheduled messages soonest first');
  assert.deepEqual(rowIds(el, 'past'), ['3', '5', '1'], 'the past group does not hold the other messages newest send first');

  const upcoming = group(el, 'upcoming');
  const past = group(el, 'past');

  assert.ok(upcoming, 'the section lists no upcoming group');
  assert.ok(past, 'the section lists no past group');

  assert.ok(row(el, 2).textContent.includes('soon'), 'the upcoming row does not carry the message text');
  assert.ok(!past.textContent.includes('soon'), 'the past group carries a message whose window has not opened');

  listReply = { status: 200, body: { messages: [] } };
});

test('each row carries clone and delete as the icon buttons the other sections use', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  // every row holds exactly two icon buttons, each naming its action through its
  // aria-label, each drawing a material icon the way the api-key and tools rows do
  for (const messageId of ['1', '2', '3', '4', '5']) {
    const held = iconButtons(row(el, messageId));

    assert.equal(held.length, 2, `row ${messageId} does not carry exactly two icon buttons`);

    const labels = held.map((node) => node.getAttribute('aria-label'));

    assert.deepEqual(labels.sort(), ['Clone message', 'Delete message'], `row ${messageId} does not name its two actions`);

    for (const node of held) {
      const icon = node.querySelector('.material-icons');

      assert.ok(icon, `the ${node.getAttribute('aria-label')} button on row ${messageId} draws no material icon`);
      assert.equal(icon.getAttribute('aria-hidden'), 'true', `the icon on row ${messageId} is read out as its name`);
      assert.equal(
        node.innerHTML.includes(node.getAttribute('aria-label') === 'Clone message' ? 'content_copy' : 'delete'),
        true,
        `the ${node.getAttribute('aria-label')} button on row ${messageId} draws the wrong icon`,
      );
    }
  }

  listReply = { status: 200, body: { messages: [] } };
});

// The clone and delete buttons ride the row's right side as one group with the standard
// padding between them — a wide row's leftover space must never spread the two apart.
test('the row keeps its two buttons together at its right side', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  for (const messageId of ['1', '2', '3', '4', '5']) {
    const held = row(el, messageId);
    const top = findAll(held, (node) => node.classList?.contains('row') && node.classList?.contains('top'))[0];
    const buttons = iconButtons(held);

    // both buttons share one parent, and that parent is the row's last group: nothing the
    // row lays out can land between the two buttons
    const group = buttons[0].parent;

    assert.ok(group && group !== top, `row ${messageId} does not group its two buttons in one element`);
    assert.equal(group.parent, top, `row ${messageId} does not carry its button group on the row itself`);
    assert.equal(top.children.at(-1), group, `row ${messageId} does not keep its button group at the row's right side`);
    assert.deepEqual(
      group.children,
      buttons,
      `row ${messageId} carries more than its two buttons in the group`,
    );
  }

  listReply = { status: 200, body: { messages: [] } };
});

test('the section says so when the server holds no messages', async () => {
  calls.length = 0;
  listReply = { status: 200, body: { messages: [] } };

  const el = openMessage();

  await settle();

  assert.equal(listCalls().length, 1, `the section read the list ${listCalls().length} times, want once`);
  assert.equal(group(el, 'upcoming'), null, 'an empty list drew an upcoming group');
  assert.equal(group(el, 'past'), null, 'an empty list drew a past group');

  assert.match(el.textContent, /no messages/i, 'the section does not say the server holds no messages');
});

test('a send joins the list once the server answers', async () => {
  const el = openMessage();

  await settle();

  listReply = {
    status: 200,
    body: { messages: [{ id: 9, text: 'fresh', sentAt: new Date().toISOString() }] },
  };

  field(el, 'textarea[name="text"]').value = 'fresh';

  submit(el);
  await settle();

  assert.deepEqual(rowIds(el, 'past'), ['9'], 'the sent message did not join the list');

  listReply = { status: 200, body: { messages: [] } };
});

// Duplicating an old message copies its text only — the window fields stay empty, so a
// clone never carries a window the new send did not ask for.
test('clone copies the text and leaves the window fields empty', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  press(button(row(el, 5), 'Clone message'));

  assert.equal(field(el, 'textarea[name="text"]').value, 'window opened', 'clone did not copy the text');
  assert.equal(field(el, 'input[name="notBefore"]').value, '', 'clone copied the show-from instant');
  assert.equal(field(el, 'input[name="notAfter"]').value, '', 'clone copied the show-until instant');
  assert.equal(sendControl(el).disabled, false, 'clone filled the text field but left the send control dark');

  listReply = { status: 200, body: { messages: [] } };
});

test('clone is confirmed through the snackbar', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  press(button(row(el, 1), 'Clone message'));

  assert.equal(snackbar(), 'Message copied to the form', 'clone was not confirmed');

  listReply = { status: 200, body: { messages: [] } };
});

test('clone of a message without a window leaves the window fields empty', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  field(el, 'input[name="notBefore"]').value = '2026-12-08T20:30';
  field(el, 'input[name="notAfter"]').value = '2026-12-09T02:00';

  press(button(row(el, 3), 'Clone message'));

  assert.equal(field(el, 'input[name="notBefore"]').value, '', 'clone left a show-from the message does not have');
  assert.equal(field(el, 'input[name="notAfter"]').value, '', 'clone left a show-until the message does not have');

  listReply = { status: 200, body: { messages: [] } };
});

test('delete removes the row once the server has answered', async () => {
  listReply = { status: 200, body: listOfMessages() };

  const el = openMessage();

  await settle();

  let release;

  deleteGate = new Promise((resolve) => {
    release = () => resolve({
      status: 200,
      ok: true,
      async json() {
        return {};
      },
    });
  });

  press(button(row(el, 3), 'Delete message'));
  await settle();

  assert.deepEqual(deleteCalls().map((call) => call.url), ['/api/admin/message/3'], 'the delete did not name the message the row carries');

  assert.ok(row(el, 3), 'the row left before the server answered the delete');

  release();
  await settle();

  assert.equal(row(el, 3) ?? null, null, 'the row stayed after the server answered the delete');
  assert.equal(snackbar(), 'Message deleted', 'the delete was not confirmed');

  listReply = { status: 200, body: { messages: [] } };
});

test('a refused delete leaves the row standing and says so', async () => {
  listReply = { status: 200, body: listOfMessages() };

  deleteReply = { status: 500, body: null };

  const el = openMessage();

  await settle();

  press(button(row(el, 3), 'Delete message'));
  await settle();

  assert.ok(row(el, 3), 'a refused delete removed the row');
  assert.equal(snackbar(), 'The delete was refused', 'the refusal was not said');

  deleteReply = { status: 200, body: {} };
  listReply = { status: 200, body: { messages: [] } };
});

test('the two window fields sit side by side in one inline row', () => {
  const el = openMessage();

  const inline = findAll(messageForm(el), (node) => node.classList?.contains('field-inline'))[0];

  assert.ok(inline, 'the window fields do not sit in an inline row');

  const notBefore = inline.querySelector('input[name="notBefore"]');
  const notAfter = inline.querySelector('input[name="notAfter"]');

  assert.ok(notBefore, 'the inline row does not carry the show-from field');
  assert.ok(notAfter, 'the inline row does not carry the show-until field');

  // the sheet is read as written: the row's own rule declares the flex that seats them side by side
  const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');
  const adminCss = readFileSync(join(stylesDir, 'admin.css'), 'utf8');

  assert.match(
    adminCss,
    /rdio-admin \.rdio-message-form \.field-inline\s*\{[^}]*display:\s*flex/,
    "the stylesheet does not lay the message form's inline row out as a flex row",
  );
});

test("the list's change is a subtle fade the reduced-motion preference answers", () => {
  const stylesDir = join(dirname(fileURLToPath(import.meta.url)), '..', 'styles');
  const adminCss = readFileSync(join(stylesDir, 'admin.css'), 'utf8');

  assert.match(
    adminCss,
    /rdio-admin \.rdio-message-row\s*\{[^}]*animation:/,
    'the list rows do not carry the subtle change the section shows when the list changes',
  );

  assert.match(
    adminCss,
    /prefers-reduced-motion[\s\S]*?\.rdio-message-row\s*\{[^}]*animation:\s*none/,
    'the rows keep their animation under the reduced-motion preference',
  );
});