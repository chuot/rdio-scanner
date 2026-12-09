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

// Scanner storage adapter: exact legacy keys, rdio-scanner as the
// livefeed fallback, rdio-scanner-lfm-<id> per listener, and
// rdio-scanner-pin handled by domain/pin.

import { STORAGE_KEY_LEGACY, STORAGE_KEY_LFM } from '../domain/livefeed-map.js';

export function createStorage({ localStorage }) {
  return {
    local: localStorage,

    readLivefeedMap(instanceId) {
      try {
        let store = localStorage.getItem(`${STORAGE_KEY_LFM}-${instanceId}`);

        if (store === null) {
          store = localStorage.getItem(STORAGE_KEY_LEGACY);
        }

        return (store !== null ? JSON.parse(store) : {}) ?? {};
      } catch {
        return {};
      }
    },

    writeLivefeedMap(instanceId, encoded) {
      localStorage.setItem(`${STORAGE_KEY_LFM}-${instanceId}`, JSON.stringify(encoded));
    },

    clearAll() {
      localStorage.clear();
    },
  };
}
