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

// Application store: slice-based subscriptions with structural diffing,
// replacing the legacy RdioScannerService EventEmitter.

export function createStore(initialState = {}) {
  const state = { ...initialState };
  const subscriptions = new Set();

  return {
    getState() {
      return state;
    },

    setState(partial) {
      const changed = {};

      for (const [key, value] of Object.entries(partial)) {
        if (!deepEqual(state[key], value)) {
          state[key] = value;
          changed[key] = value;
        }
      }

      if (Object.keys(changed).length === 0) return;

      // Notify a snapshot of the subscriptions as this notification started,
      // skipping the ones released on the way.
      for (const subscription of [...subscriptions]) {
        if (!subscriptions.has(subscription)) continue;

        const event = {};
        let touched = false;

        for (const key of subscription.keys) {
          if (key in changed) {
            event[key] = changed[key];
            touched = true;
          }
        }

        if (touched) subscription.callback(event);
      }
    },

    subscribe(keys, callback) {
      const declared = Array.isArray(keys) ? keys : [keys];
      const subscription = { keys: declared, callback };

      subscriptions.add(subscription);

      return () => subscriptions.delete(subscription);
    },
  };
}

export function deepEqual(a, b) {
  if (a === b) return true;

  if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false;

  if (Array.isArray(a) !== Array.isArray(b)) return false;

  const aKeys = Object.keys(a);
  const bKeys = Object.keys(b);

  if (aKeys.length !== bKeys.length) return false;

  return aKeys.every((key) => key in b && deepEqual(a[key], b[key]));
}
