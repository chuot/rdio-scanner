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

// PIN storage and listener auth state machine: the pin is persisted
// base64, the server answers restricted routes with PIN, MAX after 5
// attempts, XPR on expiry.

export const PIN_STORAGE_KEY = 'rdio-scanner-pin';

export function encodePin(pin) {
  return btoa(pin);
}

export function decodePin(encoded) {
  return atob(encoded);
}

export function readPin(storage) {
  const pin = storage.getItem(PIN_STORAGE_KEY);
  return pin ? decodePin(pin) : undefined;
}

export function savePin(storage, pin) {
  storage.setItem(PIN_STORAGE_KEY, encodePin(pin));
}

export function clearPin(storage) {
  storage.removeItem(PIN_STORAGE_KEY);
}

export function initialAuthState() {
  return { status: 'anonymous', denied: false };
}

export function nextAuthState(state, event) {
  switch (event.type) {
    case 'pin-prompt':
      return { status: 'pin-required', denied: state.status === 'authenticating' };
    case 'pin-submit':
      return { status: 'authenticating', denied: false };
    case 'config':
      return { status: 'authenticated', denied: false };
    case 'too-many':
      return { status: 'too-many', denied: false };
    case 'expired':
      return { status: 'expired', denied: false };
    case 'disconnected':
      return initialAuthState();
    default:
      return state;
  }
}
