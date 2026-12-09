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

// tests for application/listener-use-cases: the pull when the configuration arrives, the MSG
// frame, and the acknowledgment that keeps a message from coming back on the device.
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { createListenerUseCases } from '../application/listener-use-cases.js';
import { createStore } from '../../../common/frontend/application/store.js';
import { MESSAGE_CURSOR_STORAGE_KEY } from '../domain/message-cursor.js';

function createFakeSocket() {
    const sent = [];
    const subscribers = new Set();

    return {
        sent,
        send: (command, payload, flag) => sent.push([command, payload, flag]),
        subscribe: (cb) => {
            subscribers.add(cb);
            return () => subscribers.delete(cb);
        },
        inject: (command, payload, flag) => {
            for (const cb of subscribers) cb({ type: 'message', command, payload, flag });
        },
        linked: () => {
            for (const cb of subscribers) cb({ type: 'linked' });
        },
    };
}

function createFakeStorage(initial = {}) {
    const map = new Map(Object.entries(initial));

    return {
        local: {
            getItem: (k) => (map.has(k) ? map.get(k) : null),
            setItem: (k, v) => map.set(k, String(v)),
            removeItem: (k) => map.delete(k),
            clear: () => map.clear(),
        },
        readLivefeedMap: (instanceId) => {
            const raw = map.get(`rdio-scanner-lfm-${instanceId}`);
            return raw ? JSON.parse(raw) : {};
        },
        writeLivefeedMap: (instanceId, encoded) => map.set(`rdio-scanner-lfm-${instanceId}`, JSON.stringify(encoded)),
        get stored() {
            return map;
        },
    };
}

function createFakeAudio() {
    return {
        playCall: () => ({ stop: () => {} }),
        playOscillators: async () => {},
        suspend: () => {},
        resume: () => {},
        download: () => {},
    };
}

function createFakeTimers() {
    const scheduled = [];

    return {
        scheduled,
        setTimeoutImpl: (cb, delay) => {
            const entry = { cb, delay };
            scheduled.push(entry);
            return entry;
        },
        clearTimeoutImpl: (entry) => scheduled.splice(scheduled.indexOf(entry), 1),
        fireAll: () => {
            const pending = [...scheduled];
            scheduled.length = 0;
            pending.forEach((e) => e.cb());
        },
    };
}

const cfgPayload = {
    systems: [
        { id: 10, label: 'SYS1', talkgroups: [{ id: 100, label: 'TG1', groups: ['Fire'], tag: 'T1' }] },
    ],
    groups: { Fire: { 10: [100] } },
    groupsData: [{ id: 1, label: 'Fire' }],
    tags: { T1: { 10: [100] } },
    tagsData: [{ id: 2, label: 'T1' }],
};

function setup(options = {}) {
    const socket = createFakeSocket();
    const storage = createFakeStorage(options.storage);
    const audio = options.audio ?? createFakeAudio();
    const timers = createFakeTimers();
    const store = createStore({});

    const useCases = createListenerUseCases({
        socket,
        storage,
        audio,
        store,
        instanceId: 'default',
        ...timers,
    });

    return { useCases, socket, storage, audio, timers, store };
}

describe('application/listener-use-cases — the pull when the listener forms', () => {
    it('CFG asks for the unread messages with the cursor the device acknowledged', () => {
        const { socket, storage } = setup({ storage: { [MESSAGE_CURSOR_STORAGE_KEY]: '7' } });

        socket.inject('CFG', cfgPayload);

        assert.deepEqual(socket.sent, [['MSG', 7, undefined]], 'the configuration that made this connection a listener did not ask for its unread messages');
    });

    it('a listener that never acknowledged pulls from zero', () => {
        const { socket } = setup();

        socket.inject('CFG', cfgPayload);

        assert.deepEqual(socket.sent, [['MSG', 0, undefined]], 'a listener with no cursor did not pull from the beginning');
    });

    it('a corrupted cursor pulls from zero, so it cannot suppress the message', () => {
        const { socket } = setup({ storage: { [MESSAGE_CURSOR_STORAGE_KEY]: 'not-a-number' } });

        socket.inject('CFG', cfgPayload);

        assert.deepEqual(socket.sent, [['MSG', 0, undefined]], 'a corrupted cursor pulled from a place that suppresses the message');
    });
});

describe('application/listener-use-cases — the MSG frame', () => {
    it('a message is shown as it arrives', () => {
        const { socket, store } = setup();

        socket.inject('MSG', { id: 5, text: 'Bridge closed for repairs tonight' });

        assert.deepEqual(store.getState().message, { id: 5, text: 'Bridge closed for repairs tonight' });
    });

    it('a message at or behind the acknowledged cursor is never shown', () => {
        const { socket, store } = setup({ storage: { [MESSAGE_CURSOR_STORAGE_KEY]: '5' } });

        socket.inject('MSG', { id: 5, text: 'already seen' });
        socket.inject('MSG', { id: 3, text: 'older still' });

        assert.equal(store.getState().message, undefined, 'a message the device already acknowledged was shown again');
    });

    it('a frame that is not a well-formed message is ignored', () => {
        const { socket, store } = setup();

        for (const payload of [
            null,
            undefined,
            'text',
            42,
            { text: 'no identifier' },
            { id: 5 },
            { id: 'five', text: 'x' },
            { id: 1.5, text: 'x' },
            { id: -1, text: 'x' },
            { id: 9007199254740993, text: 'x' },
            { id: 5, text: 42 },
            { id: 5, text: '' },
        ]) {
            socket.inject('MSG', payload);
        }

        assert.equal(store.getState().message, undefined, 'a frame that is not a well-formed message changed what the listener shows');
    });

    it('a second message replaces the first', () => {
        const { socket, store } = setup();

        socket.inject('MSG', { id: 5, text: 'first' });
        socket.inject('MSG', { id: 6, text: 'second' });

        assert.equal(store.getState().message.id, 6, 'the newer message did not replace the one on screen');
        assert.equal(store.getState().message.text, 'second', 'the newer message did not replace the text on screen');
    });

    it('the same message arriving again re-notifies, so a dialog dismissed without acknowledging comes back', () => {
        const { socket, store } = setup();

        let notified = 0;

        store.subscribe(['message', 'messageSeq'], () => { notified += 1; });

        socket.inject('MSG', { id: 5, text: 'x' });
        socket.inject('MSG', { id: 5, text: 'x' });

        assert.equal(notified, 2, 'the same message arriving twice notified fewer times than twice');
    });
});

describe('application/listener-use-cases — the acknowledgment', () => {
    it('acknowledging keeps the identifier as the cursor and takes the message down', () => {
        const { useCases, socket, storage, store } = setup();

        socket.inject('MSG', { id: 5, text: 'x' });

        useCases.acknowledgeMessage();

        assert.equal(storage.stored.get(MESSAGE_CURSOR_STORAGE_KEY), '5', 'acknowledging did not keep the message identifier as the device cursor');
        assert.equal(store.getState().message, null, 'acknowledging left the message in the page state');
    });

    it('acknowledging keeps the newest message shown', () => {
        const { useCases, socket, storage } = setup();

        socket.inject('MSG', { id: 5, text: 'first' });
        socket.inject('MSG', { id: 6, text: 'second' });

        useCases.acknowledgeMessage();

        assert.equal(storage.stored.get(MESSAGE_CURSOR_STORAGE_KEY), '6', 'acknowledging did not keep the newest message shown as the cursor');
    });

    it('acknowledging with nothing shown does nothing', () => {
        const { useCases, storage } = setup();

        useCases.acknowledgeMessage();

        assert.equal(storage.stored.has(MESSAGE_CURSOR_STORAGE_KEY), false, 'acknowledging nothing wrote a cursor');
    });
});

describe('application/listener-use-cases — the queue of scheduled messages', () => {
    it('a scheduled message that arrives while one is on screen waits', () => {
        const { socket, store } = setup();

        socket.inject('MSG', { id: 5, text: 'on screen' });
        socket.inject('MSG', { id: 6, text: 'waiting', notBefore: 1765440000000 });

        assert.deepEqual(store.getState().message, { id: 5, text: 'on screen' }, 'the scheduled message took the dialog instead of waiting');
    });

    it('a scheduled message that arrives with nothing on screen is shown at once', () => {
        const { socket, store } = setup();

        socket.inject('MSG', { id: 5, text: 'the window opened', notBefore: 1765440000000 });

        assert.deepEqual(store.getState().message, { id: 5, text: 'the window opened' }, 'the scheduled message did not show when its window opened');
    });

    it('acknowledging shows the next queued message', () => {
        const { useCases, socket, storage, timers, store } = setup();

        socket.inject('MSG', { id: 5, text: 'first' });
        socket.inject('MSG', { id: 6, text: 'second', notBefore: 1765440000000 });

        useCases.acknowledgeMessage();

        assert.equal(store.getState().message, null, 'the acknowledged message did not leave the page state');

        timers.fireAll();

        assert.deepEqual(store.getState().message, { id: 6, text: 'second' }, 'acknowledging did not show the queued message');
        assert.equal(storage.stored.get(MESSAGE_CURSOR_STORAGE_KEY), '5', 'showing the queued message did not keep the acknowledged identifier as the cursor');
    });

    it('the queue shows in the order the messages arrived', () => {
        const { useCases, socket, storage, timers, store } = setup();

        socket.inject('MSG', { id: 5, text: 'first' });
        socket.inject('MSG', { id: 6, text: 'second', notBefore: 1765440000000 });
        socket.inject('MSG', { id: 7, text: 'third', notBefore: 1765440006000 });

        useCases.acknowledgeMessage();
        timers.fireAll();

        assert.deepEqual(store.getState().message, { id: 6, text: 'second' }, 'the queue did not show the message that arrived first');

        useCases.acknowledgeMessage();
        timers.fireAll();

        assert.deepEqual(store.getState().message, { id: 7, text: 'third' }, 'the queue did not show the message that arrived second');
        assert.equal(storage.stored.get(MESSAGE_CURSOR_STORAGE_KEY), '6', 'the cursor did not follow the queue');
    });

    it('acknowledging with an empty queue pulls with the new cursor', () => {
        const { useCases, socket, storage } = setup();

        socket.inject('MSG', { id: 5, text: 'x' });

        useCases.acknowledgeMessage();

        assert.deepEqual(socket.sent, [['MSG', 5, undefined]], 'acknowledging with nothing queued did not pull with the new cursor');
        assert.equal(storage.stored.get(MESSAGE_CURSOR_STORAGE_KEY), '5', 'the pull did not carry the acknowledged identifier');
    });

    it('an immediate message still replaces the open dialog instead of joining the queue', () => {
        const { socket, store } = setup();

        socket.inject('MSG', { id: 5, text: 'first' });
        socket.inject('MSG', { id: 6, text: 'waiting', notBefore: 1765440000000 });
        socket.inject('MSG', { id: 7, text: 'now' });

        assert.deepEqual(store.getState().message, { id: 7, text: 'now' }, 'the immediate message did not replace what the page shows');
    });

    it('a frame whose window opening is not a window opening is ignored', () => {
        const { socket, store } = setup();

        for (const notBefore of [0, -1, 1.5, 'soon', {}]) {
            socket.inject('MSG', { id: 5, text: 'x', notBefore });
        }

        assert.equal(store.getState().message, undefined, 'a frame carrying a window opening that is no window opening changed what the listener shows');
    });

    it('the message already on screen arriving again re-notifies instead of joining the queue', () => {
        const { socket, store } = setup();

        let notified = 0;

        store.subscribe(['message', 'messageSeq'], () => { notified += 1; });

        socket.inject('MSG', { id: 5, text: 'x', notBefore: 1765440000000 });
        socket.inject('MSG', { id: 5, text: 'x', notBefore: 1765440000000 });

        assert.equal(notified, 2, 'the message on screen arriving again did not re-notify');
        assert.deepEqual(store.getState().message, { id: 5, text: 'x' }, 'the message on screen arriving again changed what the page shows');
    });
});
