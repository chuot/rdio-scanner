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

// the listener's message dialog: the operator's message arrives as a modal that leaves
// the audio playing, and only its acknowledgment keeps the message from coming back on
// the device.

import './dom-shim.js';

import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { getAppContext } from '../application/context.js';
import { MESSAGE_CURSOR_STORAGE_KEY } from '../domain/message-cursor.js';

import '../../../common/frontend/presentation/ui/primitives.js';

import '../presentation/listener/rdio-app.js';

import { findAll } from './dom-shim.js';

let current = null;

// The page the dialog is shown on: the previous shell disconnected first, so a test
// never answers a dialog another test's shell opened, and the message state and the
// cursor start where every test starts them — nothing shown, nothing acknowledged.
function shell() {
    current?.disconnectedCallback?.();

    document.body.replaceChildren();

    getAppContext().store.setState({ message: null });

    window.localStorage.removeItem(MESSAGE_CURSOR_STORAGE_KEY);

    const el = document.createElement('rdio-app');

    // the promo is a timer the browser owns: the shim hands it to the test during
    // the render, left unrun, and the real clock comes back before the reading.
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

    current = el;

    return el;
}

// The audio engine as the message must leave it: every way the page could reach for it
// is recorded, and a message that touches one is a message that stopped the audio.
function watchedAudio() {
    const calls = [];
    const audio = getAppContext().audio;

    for (const name of ['playCall', 'playOscillators', 'suspend', 'resume', 'download']) {
        if (typeof audio[name] !== 'function') continue;

        const original = audio[name];

        audio[name] = (...args) => {
            calls.push(name);
            return original(...args);
        };
    }

    return calls;
}

function messageDialogs() {
    return findAll(document.body, (node) => node.tag === 'rdio-dialog');
}

// The message as the listener sees it: what the dialog is named for, what it says, and
// the one answer it offers.
function shown() {
    const open = messageDialogs();

    assert.equal(open.length, 1, `the page shows ${open.length} message dialogs, want one`);

    const dialog = open[0];
    const body = dialog.querySelector('.rdio-dialog-body');

    assert.ok(body, 'the message dialog carries no body to read the message out of');

    return {
        dialog,
        title: dialog.getAttribute('aria-label'),
        text: body.textContent,
        answers: findAll(dialog, (node) => node.tag === 'button').map((button) => button.textContent.trim()),
    };
}

function show(message) {
    getAppContext().store.setState({ message });
}

function acknowledge() {
    const { dialog } = shown();
    const button = findAll(dialog, (node) => node.tag === 'button' && node.textContent.trim() === 'OK')[0];

    assert.ok(button, 'the message dialog offers no OK answer');

    button.click();
}

// The page's socket as the test answers the server with: the context builds the
// socket the moment the page first asks for it, and a reading that needs a frame
// from the server delivers one here, the way a browser would receive it.
const openedSockets = [];

globalThis.WebSocket = class {
    constructor(url) {
        this.url = url;
        this.sent = [];
        openedSockets.push(this);
    }

    send(data) {
        this.sent.push(data);
    }

    close() {}
};

let delivered = false;

function deliver(command, payload) {
    const socket = openedSockets[openedSockets.length - 1];

    // the first frame opens the connection the way a browser's would: the
    // adapter hands the page its message handler once the socket is open.
    if (!delivered) {
        socket.onopen?.();
        delivered = true;
    }

    socket.onmessage?.({ data: JSON.stringify([command, payload]) });
}

// The advance to the next queued message rides the next turn of the loop, so the
// dialog the acknowledgment closed makes room for the one that follows.
function nextTurn() {
    return new Promise((resolve) => setTimeout(resolve, 0));
}

describe('the listener message dialog', () => {
    it('a message opens a dialog that names itself and offers one acknowledgment', () => {
        shell();

        show({ id: 5, text: 'Bridge closed for repairs tonight' });

        const open = shown();

        assert.ok(open.title, 'the dialog is named for nothing');
        assert.equal(open.text, 'Bridge closed for repairs tonight', 'the dialog does not carry the message');
        assert.deepEqual(open.answers, ['OK'], 'the dialog does not offer exactly one OK answer');
    });

    it('a message never touches the audio engine', () => {
        shell();

        const calls = watchedAudio();

        show({ id: 5, text: 'x' });

        assert.deepEqual(calls, [], 'showing a message reached for the audio engine');
    });

    it('acknowledging keeps the identifier and takes the dialog down', () => {
        shell();

        show({ id: 5, text: 'x' });

        acknowledge();

        assert.equal(messageDialogs().length, 0, 'acknowledging left the dialog on the page');
        assert.equal(window.localStorage.getItem(MESSAGE_CURSOR_STORAGE_KEY), '5', 'acknowledging did not keep the message identifier as the device cursor');
        assert.equal(getAppContext().store.getState().message, null, 'acknowledging left the message in the page state');
    });

    it('a message that arrives while one is on screen replaces its text, and acknowledging keeps the newest', () => {
        shell();

        show({ id: 5, text: 'first' });
        show({ id: 6, text: 'second' });

        const open = shown();

        assert.equal(open.text, 'second', 'the newer message did not replace the text on screen');

        acknowledge();

        assert.equal(window.localStorage.getItem(MESSAGE_CURSOR_STORAGE_KEY), '6', 'acknowledging did not keep the newest message shown as the cursor');
    });

    it('Escape leaves the message unacknowledged', () => {
        shell();

        show({ id: 5, text: 'x' });

        shown().dialog.dispatchEvent({ type: 'keydown', key: 'Escape' });

        assert.equal(messageDialogs().length, 0, 'Escape left the dialog standing');
        assert.equal(window.localStorage.getItem(MESSAGE_CURSOR_STORAGE_KEY), null, 'closing without acknowledging kept a cursor');
    });
});

describe('the listener message queue', () => {
    it('acknowledging shows the next queued message as a new dialog', async () => {
        shell();

        deliver('MSG', { id: 5, text: 'first' });

        assert.equal(shown().text, 'first', 'the first message did not open its dialog');

        deliver('MSG', { id: 6, text: 'second', notBefore: 1765440000000 });

        assert.equal(shown().text, 'first', 'the scheduled message took the open dialog instead of waiting');

        acknowledge();

        assert.equal(messageDialogs().length, 0, 'the acknowledged message did not leave the page');

        await nextTurn();

        const open = shown();

        assert.equal(open.text, 'second', 'acknowledging did not show the queued message');
        assert.deepEqual(open.answers, ['OK'], 'the queued message dialog does not offer exactly one OK answer');
        assert.equal(window.localStorage.getItem(MESSAGE_CURSOR_STORAGE_KEY), '5', 'the queued message did not keep the acknowledged identifier as the cursor');
    });

    it('an immediate message replaces the open dialog even while one waits', () => {
        shell();

        deliver('MSG', { id: 5, text: 'first' });
        deliver('MSG', { id: 6, text: 'waiting', notBefore: 1765440000000 });
        deliver('MSG', { id: 7, text: 'now' });

        assert.equal(shown().text, 'now', 'the immediate message did not replace what the page shows');
    });
});
