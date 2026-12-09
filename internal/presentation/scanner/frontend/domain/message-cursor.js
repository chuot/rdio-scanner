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