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

// tests for the admin application context: it carries the admin slice and nothing else
import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { createAdminContext } from '../application/admin-context.js';

function createFakes() {
    const make = () => {
        const store = new Map();

        return {
            store,
            getItem: (key) => (store.has(key) ? store.get(key) : null),
            setItem: (key, value) => store.set(key, String(value)),
            removeItem: (key) => store.delete(key),
            clear: () => store.clear(),
        };
    };

    return { localStorage: make(), sessionStorage: make() };
}

function createWiring() {
    const fakes = createFakes();

    return {
        ...fakes,
        context: createAdminContext({
            location: new URL('http://localhost/admin/'),
            localStorage: fakes.localStorage,
            sessionStorage: fakes.sessionStorage,
        }),
    };
}

describe('application/admin-context — the storage port', () => {
    it('keeps the admin token in sessionStorage and never touches localStorage', () => {
        const { localStorage, sessionStorage, context } = createWiring();

        assert.equal(context.storage.getAdminToken(), '');

        context.storage.setAdminToken('jwt-token');

        assert.equal(sessionStorage.getItem('rdio-scanner-admin-token'), 'jwt-token');
        assert.equal(context.storage.getAdminToken(), 'jwt-token');
        assert.equal(localStorage.store.size, 0);
    });

    it('carries no listener storage behavior into the admin composition root', () => {
        const { context } = createWiring();

        for (const name of ['local', 'session', 'readLivefeedMap', 'writeLivefeedMap', 'clearAll']) {
            assert.equal(name in context.storage, false, `the admin storage must not carry ${name}`);
        }
    });
});
