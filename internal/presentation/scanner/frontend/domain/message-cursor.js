// The listener's message cursor: the identifier of the last message the listener
// acknowledged, persisted so a reload does not show the same message again. A value
// that is not a non-negative integer within the exact-integer range of JSON numbers
// is treated as no cursor, so a corrupted value cannot suppress every future message.

export const MESSAGE_CURSOR_STORAGE_KEY = 'rdio-scanner-message-cursor';

export function readMessageCursor(storage) {
    const stored = storage.getItem(MESSAGE_CURSOR_STORAGE_KEY);

    if (stored === null) {
        return 0;
    }

    const cursor = Number(stored);

    if (!Number.isSafeInteger(cursor) || cursor < 0) {
        return 0;
    }

    return cursor;
}

export function saveMessageCursor(storage, cursor) {
    storage.setItem(MESSAGE_CURSOR_STORAGE_KEY, String(cursor));
}