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

// tests for domain/message-cursor: the listener's cursor storage
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import {
    MESSAGE_CURSOR_STORAGE_KEY,
    readMessageCursor,
    saveMessageCursor,
} from '../domain/message-cursor.js';

function createStorage() {
    const store = new Map();

    return {
        getItem: (key) => (store.has(key) ? store.get(key) : null),
        setItem: (key, value) => store.set(key, String(value)),
        removeItem: (key) => store.delete(key),
    };
}

describe('domain/message-cursor — storage', () => {
    it('uses a key of its own', () => {
        assert.equal(MESSAGE_CURSOR_STORAGE_KEY, 'rdio-scanner-message-cursor');
    });

    it('a stored cursor round-trips', () => {
        const storage = createStorage();

        saveMessageCursor(storage, 42);

        assert.equal(storage.getItem(MESSAGE_CURSOR_STORAGE_KEY), '42');
        assert.equal(readMessageCursor(storage), 42);
    });

    it('the largest cursor JSON numbers hold exactly round-trips', () => {
        const storage = createStorage();

        saveMessageCursor(storage, Number.MAX_SAFE_INTEGER);

        assert.equal(readMessageCursor(storage), Number.MAX_SAFE_INTEGER);
    });

    it('readMessageCursor reads zero when nothing is stored', () => {
        assert.equal(readMessageCursor(createStorage()), 0);
    });

    it('a corrupt stored cursor reads as zero', () => {
        const storage = createStorage();

        storage.setItem(MESSAGE_CURSOR_STORAGE_KEY, 'not-a-number');

        assert.equal(readMessageCursor(storage), 0);
    });

    it('a negative stored cursor reads as zero', () => {
        const storage = createStorage();

        storage.setItem(MESSAGE_CURSOR_STORAGE_KEY, '-7');

        assert.equal(readMessageCursor(storage), 0);
    });

    it('a cursor that is not a whole number reads as zero', () => {
        const storage = createStorage();

        storage.setItem(MESSAGE_CURSOR_STORAGE_KEY, '1.5');

        assert.equal(readMessageCursor(storage), 0);
    });

    it('an enormous stored cursor reads as zero, because a cursor only asks for less', () => {
        const storage = createStorage();

        storage.setItem(MESSAGE_CURSOR_STORAGE_KEY, '9007199254740993');

        assert.equal(readMessageCursor(storage), 0);
    });
});