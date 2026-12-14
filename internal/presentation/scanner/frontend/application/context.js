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

// Application context: the single composition point wiring the ports
// and the listener use-cases for the listener elements.

import { createStorage } from '../infrastructure/storage.js';
import { createListenerSocket } from '../infrastructure/listener-socket.js';
import { createAudioEngine } from '../infrastructure/audio-engine.js';
import { createStore } from '../../../common/frontend/application/store.js';
import { createListenerUseCases } from './listener-use-cases.js';

export function parseInstanceId(url) {
  const params = new URL(url).searchParams;
  return params.get('id') || 'default';
}

// The listening socket's address, built from the page's address. The fragment
// comes off first, because the /reset rewrite below is end-anchored: an
// address that still carries its fragment when the rewrite runs matches
// nothing, and the /reset landing is silently lost.
export function socketUrl(href) {
  return href.replace(/#.*$/, '').replace(/^http/, 'ws').replace(/\/reset\/?$/, '/');
}

export function createAppContext({ location, localStorage, document }) {
  const instanceId = parseInstanceId(location.href);

  const storage = createStorage({ localStorage });

  if (location.pathname.endsWith('/reset')) {
    storage.clearAll();

    location.href = location.pathname.replace(/\/reset\/?$/, '/');
  }

  const socket = createListenerSocket({
    url: socketUrl(location.href),
  });

  const audio = createAudioEngine({ documentImpl: document });

  const store = createStore({
    auth: { status: 'anonymous', denied: false },
    categories: [],
    config: null,
    holdSys: false,
    holdTg: false,
    linked: false,
    listeners: 0,
    livefeedMode: 'offline',
    map: {},
    pause: false,
    playbackList: null,
    playbackListSeq: 0,
    queue: 0,
  });

  const useCases = createListenerUseCases({ socket, storage, audio, store, instanceId });

  audio.bootstrap();

  socket.connect();

  return { audio, instanceId, socket, storage, store, useCases };
}

let context = null;

export function getAppContext() {
  if (!context) {
    context = createAppContext({
      location: window.location,
      localStorage: window.localStorage,
      document: window.document,
    });
  }

  return context;
}
