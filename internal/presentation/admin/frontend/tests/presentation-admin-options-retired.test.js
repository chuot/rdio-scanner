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

// The retired options: the options section
// shows no control for the 12-hour time format, the dimmer delay, the duplicate
// detection time frame, or playback-goes-live, and the working object the section
// edits keeps only the editable keys.

import './dom-shim.js';

import assert from 'node:assert/strict';
import test from 'node:test';

import { getAdminContext } from '../application/admin-context.js';
import '../presentation/admin/rdio-admin-options.js';

import { findAll } from './dom-shim.js';

const WORKING = {
  audioConversion: 1,
  autoPopulate: true,
  branding: 'Capture Dispatch',
  disableDuplicateDetection: false,
  email: 'support@example.com',
  keypadBeeps: 'uniden',
  maxClients: 50,
  pruneDays: 30,
  showListenersCount: true,
  sortTalkgroups: false,
};

function optionsSection() {
  const { store } = getAdminContext();

  store.setState({
    'section:options': { baseline: null, working: { ...WORKING }, dirty: false, invalid: false, conflict: false },
  });

  const el = new (customElements.get('rdio-admin-options'))();

  el.connectedCallback();

  return el;
}

function fieldTitles(el) {
  return findAll(el, (node) => node.className === 'field-title').map((node) => node.textContent);
}

test('the retired options have no control in the options section', () => {
  const titles = fieldTitles(optionsSection());

  for (const retired of [
    '12-Hour Time Format',
    'Dimmer Delay',
    'Duplicate Call Detection Time Frame',
    'Playback Mode Goes Live',
  ]) {
    assert.ok(!titles.includes(retired), `the section still shows the ${retired} control`);
  }

  for (const kept of ['Max Clients', 'Prune Days', 'Branding Label', 'Keypad Beep Style']) {
    assert.ok(titles.includes(kept), `the section lost the ${kept} control`);
  }
});
