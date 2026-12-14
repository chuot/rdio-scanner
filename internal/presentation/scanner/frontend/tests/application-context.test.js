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

// tests for application/context: the address the listening socket is built
// from. A page address carrying a fragment reached the WebSocket constructor
// with the fragment on it, and every engine throws SyntaxError there: the
// context build throws before the shell's markup is written, and the page
// stays blank. The rows read the address at the composition point — the one
// place the page builds it.

import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { createAppContext } from '../application/context.js';

// The recording fake: what the constructor receives, nothing more. The swap
// into globalThis.WebSocket precedes every createAppContext call, because
// createListenerSocket's default parameter reads the global at call time and
// the context offers no seam of its own. Each test file runs in its own
// process, so the swap stays inside this file.
const instances = [];

globalThis.WebSocket = class {
    constructor(url) {
        this.url = url;
        this.readyState = 0;
        this.sent = [];
        this.onopen = null;
        this.onclose = null;
        this.onmessage = null;
        this.onerror = null;
        instances.push(this);
    }

    send(data) {
        this.sent.push(data);
    }

    close() {}
};

function fakeLocation(href) {
    // the browser's location answers pathname without the query or the
    // fragment; the fake follows, so the /reset branch reads what the page reads.
    const { pathname } = new URL(href);

    return { href, pathname };
}

function fakeStorage() {
    const store = new Map();

    return {
        getItem: (key) => (store.has(key) ? store.get(key) : null),
        setItem: (key, value) => store.set(key, String(value)),
        removeItem: (key) => store.delete(key),
        clear: () => store.clear(),
    };
}

// the audio engine's bootstrap listens on the document body; nothing presses
// anything here, so the body only has to answer.
const fakeDocument = { body: { addEventListener() {} } };

function buildFrom(href) {
    instances.length = 0;

    const context = createAppContext({
        location: fakeLocation(href),
        localStorage: fakeStorage(),
        document: fakeDocument,
    });

    return { context, url: instances[0].url };
}

describe('application/context — the socket address the page builds', () => {
    it('builds the socket address without the fragment the page address carries', () => {
        const { url } = buildFrom('http://localhost/#content');

        assert.equal(url, 'ws://localhost/');
    });

    it('changes nothing at a fragment-free page address', () => {
        const { url } = buildFrom('http://localhost/');

        assert.equal(url, 'ws://localhost/');
    });

    it('still builds wss from an https page address', () => {
        const { url } = buildFrom('https://localhost/');

        assert.equal(url, 'wss://localhost/');
    });

    // the exact /reset form clears and rewrites its address before the
    // builder sees it, fragment absorbed; the trailing-slash form is where
    // the builder's own /reset rewrite runs, and where a fragment that
    // survives that far would break it.
    it('still lands a /reset address on the rewritten root', () => {
        const { url } = buildFrom('http://localhost/reset/');

        assert.equal(url, 'ws://localhost/');
    });

    it('lands a /reset address carrying a fragment on the rewritten root, not on the fragment-carrying one', () => {
        const { url } = buildFrom('http://localhost/reset/#content');

        assert.equal(url, 'ws://localhost/');
    });

    it('carries the query string into the socket address, and reads the instance id from it', () => {
        const { context, url } = buildFrom('http://localhost/?id=abc123');

        assert.equal(url, 'ws://localhost/?id=abc123');
        assert.equal(context.instanceId, 'abc123');
    });
});
