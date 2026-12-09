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

// the listener's fullscreen: the display fills the monitor on a double-click,
// and a second double-click brings it back. The owner removed the button that
// used to sit beside the gesture, so the page carries no control naming the
// state — the double-click is the whole route in and out.

import './dom-shim.js';

import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { getAppContext } from '../application/context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/listener/rdio-app.js';
import '../presentation/listener/rdio-controls.js';
import '../presentation/listener/rdio-display.js';
import '../presentation/listener/rdio-search-panel.js';
import '../presentation/listener/rdio-select-panel.js';
import '../presentation/listener/rdio-status.js';

import { findAll } from './dom-shim.js';

// the platform's fullscreen, as the page asks for it: the way in is
// the element's own request, the way out the document's, because the
// element never carries it. the shim records both the page's calls.
function fullscreenPlatform() {
  const calls = [];

  const root = {
    requestFullscreen() {
      calls.push('request');
      document.fullscreenElement = root;
      document.dispatchEvent({ type: 'fullscreenchange', target: root });
    },
  };

  document.documentElement = root;
  document.fullscreenElement = null;

  document.exitFullscreen = () => {
    calls.push('exit');
    document.fullscreenElement = null;
    document.dispatchEvent({ type: 'fullscreenchange', target: root });
  };

  return calls;
}

function shell() {
  document.body.replaceChildren();

  getAppContext().useCases.searchCalls = () => {};

  const el = document.createElement('rdio-app');

  // the promo is a ten second timer the browser owns and the display
  // keeps its clock and progress on intervals of its own: the shim
  // hands those timers to the test during the render, left unrun.
  // the real clock comes back before the reading is taken.
  const realSetTimeout = globalThis.setTimeout;
  const realSetInterval = globalThis.setInterval;

  globalThis.setTimeout = () => 0;
  globalThis.setInterval = () => 0;

  try {
    el.connectedCallback();
  } finally {
    globalThis.setTimeout = realSetTimeout;
    globalThis.setInterval = realSetInterval;
  }

  document.body.append(el);

  return el;
}

// any control the page could name for the state: a button whose name or label
// says fullscreen. The owner removed the one that used to sit here.
function fullscreenControl(el) {
  return findAll(el, (node) => node.tag === 'button'
    && /fullscreen/i.test(node.getAttribute('aria-label') ?? node.textContent))[0] ?? null;
}

function doubleClick(el) {
  const display = findAll(el, (node) => node.tag === 'rdio-display')[0];

  display.dispatchEvent({ type: 'dblclick', target: display, bubbles: true });
}

describe('listener fullscreen — the double-click is the whole route', () => {
  it('fills the screen on a double-click', () => {
    const calls = fullscreenPlatform();
    const el = shell();

    doubleClick(el);

    assert.deepEqual(calls, ['request'], 'the double-click did not ask the page into fullscreen');
  });

  it('brings the page back on a second double-click', () => {
    const calls = fullscreenPlatform();
    const el = shell();

    doubleClick(el);
    doubleClick(el);

    assert.deepEqual(calls, ['request', 'exit'], 'the second double-click did not ask the page out of fullscreen');
  });

  it('carries no control naming the fullscreen state', () => {
    fullscreenPlatform();
    const el = shell();

    assert.equal(fullscreenControl(el), null,
      'the page carries a control naming fullscreen, which the owner removed');
  });

  it('stays out of the fullscreen request the page cannot answer', () => {
    // A browser that offers no fullscreen at all: the gesture breaks on nothing
    // and claims no state the page cannot reach.
    fullscreenPlatform();
    delete document.documentElement.requestFullscreen;

    const el = shell();

    assert.doesNotThrow(() => doubleClick(el), 'the double-click broke on a page that cannot go fullscreen');
  });
});