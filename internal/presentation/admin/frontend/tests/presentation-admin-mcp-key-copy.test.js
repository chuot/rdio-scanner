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

// What the MCP section's key field does now that the key is the credential the call history
// surface answers: the stored key shows in the open section as plain text — there is no longer a
// mask to lift — and the control beside it copies the key to the clipboard, with the API Keys
// section's own fallbacks: the document copy command on an origin the browser gives no clipboard,
// and a refusal that says so instead of staying quiet.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/admin/section-shell.js';
import '../presentation/admin/rdio-admin-mcp.js';

import {
  clearCopyCommandCalls,
  connectFields,
  copyCommandCalls,
  findAll,
  setCopyCommandAnswer,
} from './dom-shim.js';

// The stored key the section opens with: a version-4 UUID drawn the way the server's first start
// draws one, so the readings run on the shape the field really holds.
const KEY = 'a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d';

function seed() {
  const { store } = getAdminContext();

  // a snackbar or a copy command another reading left is not this reading's.
  document.body.replaceChildren();
  clearCopyCommandCalls();
  setCopyCommandAnswer(true);

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    'section:mcp': {
      baseline: { enabled: true, adminKey: KEY },
      working: { enabled: true, adminKey: KEY },
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });

  return store;
}

function attach() {
  const el = new (customElements.get('rdio-admin-mcp'))();

  document.body.append(el);
  el.connectedCallback();
  connectFields(el);

  return el;
}

// The key field the section opens with: the one labelled for the key, holding the stored key.
function keyField(root) {
  return findAll(root, (node) => node.tag === 'rdio-form-field').find(
    (node) => findAll(node, (child) => child.tag === 'label')[0]?.textContent.trim() === 'Administrator API key',
  ) ?? null;
}

function keyInput(root) {
  return keyField(root)?.querySelector('input') ?? null;
}

function copyButton(root) {
  return findAll(root, (node) => node.tag === 'button' && node.getAttribute('aria-label') === 'Copy key to clipboard')[0] ?? null;
}

function snackbarText() {
  return document.querySelector('rdio-snackbar')?.textContent ?? '';
}

// the page is given the turn the browser gives it after the press: the snackbar renders in its
// own turn, not inside the click.
function settle() {
  return new Promise((resolve) => setImmediate(resolve));
}

// The clipboard a secure origin gives the page, and the shim installs none of its own: a reading
// that needs one, or one the browser turns down, owns it.
function installClipboard({ refuses = false } = {}) {
  const writes = [];
  const previous = globalThis.navigator.clipboard;

  globalThis.navigator.clipboard = {
    writeText: async (value) => {
      writes.push(value);

      if (refuses) throw new Error('the browser refused the write');
    },
  };

  const restore = () => {
    if (previous === undefined) delete globalThis.navigator.clipboard;
    else globalThis.navigator.clipboard = previous;
  };

  return { writes, restore };
}

test('the stored key shows in the open section as plain text, with no control to lift a mask', () => {
  seed();

  const el = attach();

  const input = keyInput(el);

  assert.ok(input, 'the open section carries no Administrator API Key field');
  assert.notEqual(input.type, 'password', `the key field is a ${input.type} input: the key is the credential the call history answers with, and it shows`);
  assert.equal(input.value, KEY, `the field holds ${JSON.stringify(input.value)}, not the stored key`);

  const show = findAll(el, (node) => node.tag === 'button' && /^(Show|Hide)$/.test(node.textContent.trim()));

  assert.deepEqual(show, [], `the section still carries a show control: ${JSON.stringify(show.map((node) => node.textContent.trim()))}`);
});

test('pressing the copy control copies the stored key and says so', async () => {
  const clipboard = installClipboard();

  seed();

  const el = attach();

  const button = copyButton(el);

  assert.ok(button, 'the key field carries no copy control');

  button.dispatchEvent({ type: 'click', target: button, bubbles: true });

  await settle();

  clipboard.restore();

  assert.deepEqual(clipboard.writes, [KEY], `the clipboard was written ${JSON.stringify(clipboard.writes)}, not the stored key`);
  assert.equal(snackbarText(), 'Key copied to clipboard', `the snackbar says ${JSON.stringify(snackbarText())}`);
});

test('a clipboard the browser refuses leaves the key selected and says the copy failed', async () => {
  const clipboard = installClipboard({ refuses: true });

  clearCopyCommandCalls();
  setCopyCommandAnswer(true);

  seed();

  const el = attach();

  const button = copyButton(el);

  assert.ok(button, 'the key field carries no copy control');

  button.dispatchEvent({ type: 'click', target: button, bubbles: true });

  await settle();

  clipboard.restore();

  // A refusal on the clipboard is never answered by falling to the other way: the page says the
  // key is selected and the operator's own Ctrl+C finishes the copy.
  assert.deepEqual(copyCommandCalls(), [], 'the refused clipboard was answered by a document copy command');

  const input = keyInput(el);

  assert.equal(document.activeElement, input, `the keyboard was left on ${JSON.stringify(document.activeElement?.tag)}, not on the key field`);
  assert.equal(input.selectionStart, 0, 'the selection does not start at the key');
  assert.equal(input.selectionEnd, KEY.length, 'the selection does not cover the whole key');

  assert.match(snackbarText(), /Could not copy the key/, `the snackbar says ${JSON.stringify(snackbarText())}`);
});

test('on a page with no clipboard the copy control copies through the document copy command', async () => {
  assert.equal(globalThis.navigator.clipboard, undefined, 'the shim installed a clipboard this reading is meant to run without');

  seed();

  clearCopyCommandCalls();
  setCopyCommandAnswer(true);

  const el = attach();

  const button = copyButton(el);

  assert.ok(button, 'the key field carries no copy control');

  button.dispatchEvent({ type: 'click', target: button, bubbles: true });

  await settle();

  const input = keyInput(el);

  const calls = copyCommandCalls();

  assert.equal(calls.length, 1, `the document was asked to run ${JSON.stringify(calls.map((call) => call.command))}, not one copy command`);
  assert.equal(calls[0].command, 'copy', `the document was asked to run ${JSON.stringify(calls[0].command)}, not the copy command`);
  assert.equal(input.selectionStart, 0, 'the document copy command ran over a selection that does not start at the key');
  assert.equal(input.selectionEnd, KEY.length, 'the document copy command ran over a selection that does not cover the whole key');
  assert.equal(snackbarText(), 'Key copied to clipboard', `the snackbar says ${JSON.stringify(snackbarText())}`);
});

test('a document copy command that copies nothing leaves the key selected and says the copy failed', async () => {
  assert.equal(globalThis.navigator.clipboard, undefined, 'the shim installed a clipboard this reading is meant to run without');

  seed();

  clearCopyCommandCalls();
  setCopyCommandAnswer(false);

  const el = attach();

  const button = copyButton(el);

  assert.ok(button, 'the key field carries no copy control');

  button.dispatchEvent({ type: 'click', target: button, bubbles: true });

  await settle();

  const input = keyInput(el);

  assert.equal(document.activeElement, input, `the keyboard was left on ${JSON.stringify(document.activeElement?.tag)}, not on the key field`);
  assert.equal(input.selectionStart, 0, 'the selection does not start at the key');
  assert.equal(input.selectionEnd, KEY.length, 'the selection does not cover the whole key');

  assert.match(snackbarText(), /Could not copy the key/, `the snackbar says ${JSON.stringify(snackbarText())}`);
});