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

// admin page context: wires the admin adapter, config socket, store, use-cases
// never touches the listener socket or the listener context.

import { createTokenStorage } from '../infrastructure/token-storage.js';
import { createAdminApi } from '../infrastructure/admin-api.js';
import { createAdminSocket } from '../infrastructure/admin-socket.js';
import { ADMIN_CONFIG_SECTIONS } from '../../../common/frontend/domain/config.js';
import { createStore } from '../../../common/frontend/application/store.js';
import { createAdminUseCases } from './admin-use-cases.js';

export function createAdminContext({ location, sessionStorage }) {
  const storage = createTokenStorage({ sessionStorage });

  const sections = Object.fromEntries(
    ADMIN_CONFIG_SECTIONS.map((name) => [
      `section:${name}`,
      { baseline: null, working: null, dirty: false, invalid: false, conflict: false },
    ]),
  );

  const store = createStore({
    auth: { authenticated: false, docker: false, passwordNeedChange: false },
    config: null,
    todos: [],
    alerts: {},
    // live snapshot, the instant the server read it, and whether that read failed.
    // a failed read keeps the held numbers, marked not current.
    status: { snapshot: null, failed: false, fetchedAt: null },
    // a focus request names one control of one section, consumed once by its owner.
    focus: null,
    ...sections,
  });

  const socketUrl = new URL('/api/admin/config', location.href).href.replace(/^http/, 'ws');

  let useCases;

  const api = createAdminApi({
    storage,
    onUnauthorized: () => useCases?.sessionExpired(),
  });

  useCases = createAdminUseCases({
    api,
    storage,
    store,
    createSocket: (token) => createAdminSocket({ url: socketUrl, token }),
  });

  return { api, storage, store, useCases };
}

let context = null;

export function getAdminContext() {
  if (!context) {
    context = createAdminContext({
      location: window.location,
      sessionStorage: window.sessionStorage,
    });
  }

  return context;
}
