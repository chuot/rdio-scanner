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

// admin config WebSocket: the handshake is the raw JWT as the first text message;
// the server pushes the full Config on every change; close 1000 ends the session,
// other close codes reconnect after 2000 ms.

export const RECONNECT_DELAY_MS = 2000;

export function createAdminSocket({ url, token, WebSocketImpl = globalThis.WebSocket, setTimeoutImpl = globalThis.setTimeout, clearTimeoutImpl = globalThis.clearTimeout }) {
  let websocket = null;
  let reconnectTimer = null;

  const subscribers = new Set();

  const emit = (event) => {
    for (const callback of subscribers) callback(event);
  };

  const open = () => {
    if (!token) return;

    websocket = new WebSocketImpl(url);

    websocket.onopen = () => {
      websocket.send(token);

      websocket.onmessage = (ev) => {
        let message;
        try {
          message = JSON.parse(ev.data);
        } catch {
          console.warn(`Invalid configuration message received, ${ev.data}`);
          return;
        }

        emit({ type: 'config', config: message });
      };
    };

    websocket.onclose = (ev) => {
      if (ev.code === 1000) {
        websocket = null;
        emit({ type: 'unauthorized' });
      } else {
        reconnectTimer = setTimeoutImpl(() => open(), RECONNECT_DELAY_MS);
      }
    };
  };

  return {
    connect: open,

    close() {
      if (reconnectTimer !== null) {
        clearTimeoutImpl(reconnectTimer);
        reconnectTimer = null;
      }

      if (!websocket) return;

      websocket.onopen = null;
      websocket.onclose = null;
      websocket.onmessage = null;

      websocket.close();
      websocket = null;
    },

    subscribe(callback) {
      subscribers.add(callback);
      return () => subscribers.delete(callback);
    },
  };
}
