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