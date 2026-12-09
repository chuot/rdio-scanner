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

// tests for infrastructure/token-storage: where the admin token lives
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { ADMIN_TOKEN_KEY, createTokenStorage } from '../infrastructure/token-storage.js';

function createFakes() {
    const sessionStorage = new Map();

    return {
        sessionStorage,
        createTokenStorage: () =>
            createTokenStorage({
                sessionStorage: {
                    getItem: (key) => (sessionStorage.has(key) ? sessionStorage.get(key) : null),
                    setItem: (key, value) => sessionStorage.set(key, String(value)),
                    removeItem: (key) => sessionStorage.delete(key),
                },
            }),
    };
}

describe('infrastructure/token-storage — admin token session', () => {
    it('keeps the admin token in sessionStorage under the legacy key', () => {
        const { sessionStorage, createTokenStorage } = createFakes();
        const storage = createTokenStorage();

        assert.equal(storage.getAdminToken(), '');

        storage.setAdminToken('jwt-token');

        assert.equal(sessionStorage.get(ADMIN_TOKEN_KEY), 'jwt-token');
        assert.equal(storage.getAdminToken(), 'jwt-token');

        storage.clearAdminToken();

        assert.equal(storage.getAdminToken(), '');
        assert.equal(sessionStorage.has(ADMIN_TOKEN_KEY), false);
    });

    it('names the key the legacy client used', () => {
        assert.equal(ADMIN_TOKEN_KEY, 'rdio-scanner-admin-token');
    });
});
