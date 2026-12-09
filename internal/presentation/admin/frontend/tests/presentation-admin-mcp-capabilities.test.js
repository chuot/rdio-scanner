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

// the MCP Server section's command list: the grouped boxes the section renders
// from the endpoint's answer. The fixture is the reply
// GET /api/admin/mcp/capabilities answers, captured from the live endpoint in
// the endpoint's own shape; the Go exact-match test keeps the endpoint in step
// with the capability catalog, and this snapshot is recaptured whenever the
// catalog changes.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

import { getAdminContext } from '../application/admin-context.js';
import '../presentation/admin/section-shell.js';
import '../presentation/admin/rdio-admin-mcp.js';

import { findAll, texts } from './dom-shim.js';

const reply = JSON.parse(readFileSync(new URL('./mcp-capabilities.json', import.meta.url), 'utf8'));

// the titles the section gives each kind, in the order the server declares the
// kinds: tools, then resources, then templates, then prompts
const TITLES = ['Tools', 'Resources', 'Resource templates', 'Prompts'];

const STORED_KEY = 'a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d';

// the served reply, and the hold that keeps one read in flight while the test
// does something else to the section
let served = { status: 200, body: reply };
let held = null;

globalThis.fetch = async () => {
  if (held) await held.promise;

  return {
    status: served.status,
    ok: served.status >= 200 && served.status < 300,
    async json() {
      return structuredClone(served.body);
    },
  };
};

function seed(settings = { enabled: true, adminKey: STORED_KEY }) {
  const { store } = getAdminContext();

  store.setState({
    auth: { authenticated: true, docker: false, passwordNeedChange: false },
    'section:mcp': {
      baseline: { ...settings },
      working: { ...settings },
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });

  return store;
}

function open() {
  const el = new (customElements.get('rdio-admin-mcp'))();

  el.connectedCallback();

  return el;
}

const boxes = (el) => findAll(el, (node) => node.tag === 'rdio-admin-mcp-box');

// the title is the span beside the kind's icon: the icon carries the glyph name
// as its text, and the title is the words beside it
const boxTitle = (box) => texts(findAll(box, (node) => node.className === 'box-title').flatMap((p) => findAll(p, (node) => node.tag === 'span')))[0];

const titles = (el) => boxes(el).map(boxTitle);

test('the section renders the command list the endpoint answers', async () => {
  served = { status: 200, body: reply };
  held = null;
  seed();

  const el = open();

  await el.capabilitiesRead;

  assert.deepEqual(titles(el), TITLES, 'the section does not render one box per kind, in the order the server declares them');

  // every entry the endpoint answers is on the page, under its kind, with the
  // four words the decision names: the name, the reach, the effect, and the
  // description the row opens on
  for (const [index, group] of reply.groups.entries()) {
    const box = boxes(el)[index];
    const rows = findAll(box, (node) => node.tag === 'details');

    assert.equal(rows.length, group.capabilities.length, `the ${group.kind} box does not carry every entry the endpoint answered`);

    for (const entry of group.capabilities) {
      const row = rows.find(
        (candidate) => texts(findAll(candidate, (node) => node.className === 'capability-name'))[0] === entry.name,
      );

      assert.ok(row, `the ${group.kind} box does not render ${entry.name}`);
      assert.deepEqual(texts(findAll(row, (node) => node.className === 'capability-reach')), [entry.reach], `${entry.name} does not carry its reach`);
      assert.deepEqual(
        texts(findAll(row, (node) => node.className === `capability-effect effect-${entry.effect}`)),
        [entry.effect],
        `${entry.name} does not carry its effect`,
      );
      assert.deepEqual(
        texts(findAll(row, (node) => node.className === 'capability-description')),
        [entry.description],
        `${entry.name} does not carry its description`,
      );
    }
  }

  // the section stays whole around the list: the save bar is still the shell's one
  assert.equal(findAll(el, (node) => node.tag === 'rdio-admin-section-bar').length, 1, 'the list displaced the section bar');
});

test('a kind the server sends no entries for renders no box', async () => {
  served = {
    status: 200,
    body: { groups: reply.groups.filter((group) => group.kind !== 'resource-template') },
  };
  held = null;
  seed();

  const el = open();

  await el.capabilitiesRead;

  assert.deepEqual(titles(el), ['Tools', 'Resources', 'Prompts'], 'the section renders a box the server sent no entries for');
});

test('a read that cannot be answered renders one honest caption and leaves the section whole', async () => {
  served = { status: 500, body: {} };
  held = null;
  seed();

  const el = open();

  await el.capabilitiesRead;

  const captions = findAll(el, (node) => node.tag === 'p' && node.className === 'caption');
  const failure = captions.filter((caption) => caption.textContent === 'The command list is not available.');

  assert.equal(failure.length, 1, `the section carries ${failure.length} failure captions, want the one honest caption`);
  assert.ok(
    captions.some((caption) => /assistant/i.test(caption.textContent)),
    'the failure caption took the section introduction with it',
  );
  assert.equal(boxes(el).length, 0, 'the section renders boxes after a read that failed');
  assert.equal(findAll(el, (node) => node.tag === 'rdio-admin-section-bar').length, 1, 'the failure caption displaced the section bar');
});

test('the list survives the rebuild a save causes', async () => {
  served = { status: 200, body: reply };
  held = { promise: null, resolve: null };
  held.promise = new Promise((resolve) => {
    held.resolve = resolve;
  });
  seed();

  const el = open();

  // a save's answer lands from outside the element while the read is in flight:
  // the section rebuilds from the new slice, and the list the read answers fills
  // the rebuilt card once, not twice
  getAdminContext().store.setState({
    'section:mcp': {
      baseline: { enabled: false, adminKey: STORED_KEY },
      working: { enabled: false, adminKey: STORED_KEY },
      dirty: false,
      invalid: false,
      conflict: false,
    },
  });

  held.resolve();
  held = null;

  await el.capabilitiesRead;

  assert.deepEqual(titles(el), TITLES, 'the rebuild lost the command list or rendered it twice');
});
