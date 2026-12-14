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

// the structure the listener's keyboard and screen reader travel
// through: the skip link before every control, the region holding the
// listener's own content, and the headings naming the application and
// the two panels, written out here because they are read on screen.

import './dom-shim.js';

import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { getAppContext } from '../application/context.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/listener/rdio-app.js';
import '../presentation/listener/rdio-controls.js';
import '../presentation/listener/rdio-display.js';
import '../presentation/listener/rdio-search-panel.js';
import '../presentation/listener/rdio-select-panel.js';
import '../presentation/listener/rdio-status.js';

import { findAll } from './dom-shim.js';

const presentationDir = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');

const INDEX_HTML = join(presentationDir, 'scanner', 'frontend', 'index.html');
const STYLESHEET = join(presentationDir, 'scanner', 'frontend', 'styles', 'rdio.css');

const APP_NAME = 'Rdio Scanner';
const PANEL_NAMES = { search: 'Search', select: 'Select' };

// The body's own children, in the order the page ships them: the first thing a keyboard finds on a
// page is the first thing the page puts there.
function bodyElements(html) {
  const body = html.slice(html.indexOf('<body') + 5, html.indexOf('</body>'));

  return [...body.matchAll(/<([a-zA-Z][\w-]*)\b([^>]*)>/g)].map((m) => ({ tag: m[1], attributes: m[2] }));
}

function skipLinkTarget(html) {
  return bodyElements(html)[0]?.attributes.match(/href="#([^"]+)"/)?.[1] ?? null;
}

// the shell, rendered the way the page renders it. the promo is a ten
// second timer the browser owns, and the display keeps its clock and
// progress on intervals of its own: the shim does not model the clock,
// so those timers are handed to the test and left unrun.
function shell() {
  const el = document.createElement('rdio-app');

  const realSetTimeout = globalThis.setTimeout;
  const realSetInterval = globalThis.setInterval;
  const scheduled = [];

  globalThis.setTimeout = (fn, ms) => {
    scheduled.push([fn, ms]);

    return scheduled.length;
  };

  globalThis.setInterval = () => 0;

  try {
    el.connectedCallback();
  } finally {
    globalThis.setTimeout = realSetTimeout;
    globalThis.setInterval = realSetInterval;
  }

  el.scheduled = scheduled;

  return el;
}

function headings(root) {
  return findAll(root, (node) => /^h[1-6]$/.test(node.tag));
}

function mainRegion(el) {
  return findAll(el, (node) => node.tag === 'main')[0] ?? null;
}

// The name a screen reader says for a region: the label it carries, or the text of the heading it
// is labelled by.
function regionName(el, region) {
  const label = region.getAttribute('aria-label');

  if (label) return label.trim();

  const ids = (region.getAttribute('aria-labelledby') ?? '').split(/\s+/).filter(Boolean);

  return findAll(el, (node) => ids.includes(node.getAttribute('id'))).map((node) => node.textContent.trim()).join(' ');
}

describe('listener structure — the route into the page', () => {
  // This reading claims the file's first context build, and must stay ahead
  // of every reading that builds a shell: the context memoizes on its first
  // build, and a reading arriving later would reuse a fragment-free build
  // and read green without ever building at the fragment address.
  it('builds its content region at a page address carrying a fragment', () => {
    // the address a person arrives on when the skip link's target is on the
    // address bar, fragment and all: the build must not leave the shell empty
    // there — that is the blank page this reading holds shut.
    const realHref = globalThis.window.location.href;

    globalThis.window.location.href = 'http://localhost/#content';

    let el = null;
    let failure = null;

    try {
      el = shell();
    } catch (error) {
      failure = error;
    } finally {
      globalThis.window.location.href = realHref;
    }

    const main = el === null ? null : mainRegion(el);

    assert.ok(main,
      failure === null
        ? 'the shell carries no content region for the listener to work in'
        : `the build left the page blank and the shell carries no content region: ${failure}`);
  });

  it('opens with a skip link before every control the page owns', () => {
    const first = bodyElements(readFileSync(INDEX_HTML, 'utf8'))[0];

    assert.equal(first?.tag, 'a', `the page's first element is <${first?.tag}>, not a link the keyboard reaches first`);
    assert.match(first.attributes, /class="[^"]*\bskip\b/, 'the first link is not the skip link the guide uses');
    assert.ok(first.attributes.match(/href="#[^"]+"/), 'the skip link does not point at a place on the page');
  });

  it('brings the skip link on screen when the keyboard reaches it', () => {
    const css = readFileSync(STYLESHEET, 'utf8');

    const base = css.match(/(^|\n)\.skip\s*\{([^}]*)\}/);
    const focus = css.match(/\.skip:focus\b[^{]*\{([^}]*)\}/);

    assert.ok(base, 'the stylesheet has no resting rule for the skip link');
    assert.ok(focus, 'the stylesheet has no rule that reveals the skip link on focus');

    // parked by clipping itself, revealed by taking the clip off: a link
    // moved outside the scrollable area drops from the keyboard's route,
    // and this is the control the keyboard has to reach first.
    assert.match(base[2], /clip-path:\s*inset\(\s*50%\s*\)/,
      'the skip link is not parked out of sight at rest, so it is on the page before the operator asks for it');
    assert.match(focus[1], /clip-path:\s*none/, 'the rule that reveals the skip link does not bring it back on screen');
  });

  it('lands in the region the listener works in', () => {
    const target = skipLinkTarget(readFileSync(INDEX_HTML, 'utf8'));

    const el = shell();
    const main = mainRegion(el);

    assert.ok(main, 'the listener works outside a main region');
    assert.equal(main.getAttribute('id'), target, `the skip link points at #${target}, and the content region is #${main.getAttribute('id') ?? 'nothing'}`);

    // the landing a skip link makes moves focus to the region: a region
    // that cannot take focus keeps the focus on the page body, and the
    // keyboard starts its route over from the top.
    assert.equal(main.getAttribute('tabindex'), '-1',
      `the content region carries tabindex="${main.getAttribute('tabindex') ?? 'nothing'}", and the landing needs the region to take focus`);
  });
});

describe('listener structure — the region and its name', () => {
  it('names the main region by the application', () => {
    const el = shell();
    const main = mainRegion(el);

    assert.ok(main, 'the listener works outside a main region');
    assert.match(regionName(el, main), new RegExp(APP_NAME, 'i'), `the main region is named "${regionName(el, main)}"`);
  });

  it('keeps the content the listener reads inside the named region', () => {
    const el = shell();
    const main = mainRegion(el);

    assert.ok(main, 'the listener works outside a main region');

    for (const tag of ['rdio-status', 'rdio-display', 'rdio-controls']) {
      const surface = findAll(main, (node) => node.tag === tag)[0];

      assert.ok(surface, `the ${tag} the listener reads is outside the main region`);
    }
  });

  it('carries one heading naming the application', () => {
    const el = shell();
    const named = headings(el).filter((node) => new RegExp(APP_NAME, 'i').test(node.textContent));

    assert.equal(named.length, 1, `the page carries ${headings(el).length} headings and ${named.length} name the application`);
    assert.equal(named[0].tag, 'h1', `the heading naming the application is a <${named[0].tag}>, not the page heading`);
  });

  it('keeps the heading levels in order, with the panel headings below the app heading', () => {
    const el = shell();
    const levels = headings(el).map((node) => Number(node.tag.slice(1)));

    assert.equal(levels.filter((level) => level === 1).length, 1, 'the page does not carry exactly one app heading');
    assert.ok(!levels.some((level, i) => i > 0 && level - levels[i - 1] > 1), `the heading levels skip: ${levels.join(', ')}`);
  });
});

describe('listener structure — the panels the listener opens', () => {
  for (const [name, label] of Object.entries(PANEL_NAMES)) {
    it(`names the ${name} panel with a heading`, () => {
      const el = shell();
      const panel = findAll(el, (node) => node.tag === 'aside' && node.className.split(/\s+/).includes('panel') && node.className.split(/\s+/).includes(name))[0];

      assert.ok(panel, `the ${name} panel is not on the page`);

      const heading = headings(panel)[0];

      assert.ok(heading, `the ${name} panel opens with no heading in it`);
      assert.equal(heading.textContent.trim(), label, `the ${name} panel's heading says "${heading.textContent.trim()}"`);
    });
  }
});
