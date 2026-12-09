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

// Listener orchestration use-cases: the single owner of live-listener
// state, replacing the legacy god-service. Coordinates the socket,
// storage, audio engine, store, and the pure domain modules.

import { normalizeListenerConfig, transformCall } from '../../../common/frontend/domain/config.js';
import {
    avoidMinutes,
    decodeMap,
    encodeMap,
    isAvoided,
    rebuildMap,
    toggleAll as toggleAllMap,
    setSystemStatus as setSystemStatusMap,
    toggleTalkgroup as toggleTalkgroupMap,
} from '../domain/livefeed-map.js';
import { deriveCategories, toggleCategory as toggleCategoryMap } from '../domain/categories.js';
import { expireAvoid, nextAvoidStep } from '../domain/avoid.js';
import { resolveAlertSequence } from '../domain/alert-priority.js';
import { holdSystemMap, holdTalkgroupMap } from '../domain/hold.js';
import { enqueue, filterActive, playbackQueueCount as playbackQueueCountOf } from '../domain/playback-queue.js';
import { clearPin, initialAuthState, nextAuthState, readPin, savePin } from '../domain/pin.js';
import { readMessageCursor, saveMessageCursor } from '../domain/message-cursor.js';
import { PLAYBACK_GAP_MS } from '../infrastructure/audio-engine.js';

export const LivefeedMode = { Offline: 'offline', Online: 'online', Playback: 'playback' };

export function createListenerUseCases({
  socket,
  storage,
  audio,
  store,
  instanceId = 'default',
  setTimeoutImpl = globalThis.setTimeout,
  clearTimeoutImpl = globalThis.clearTimeout,
}) {
  let config = null;
  let livefeedMap = {};
  let categories = [];
  let livefeedMode = LivefeedMode.Offline;
  let livefeedPaused = false;

  let call = null;
  let callPrevious = null;
  let callQueue = [];
  let skipDelay = null;
  let playbackToken = 0;
  let activeHandle = null;

  let playbackList = null;
  let playbackListSeq = 0;
  let playbackPending = undefined;
  let playbackRefreshing = false;

  let priorToHoldSystem = null;
  let priorToHoldTalkgroup = null;

  let avoidTimers = new Map();

  let auth = initialAuthState();
  let listeners = 0;

  // the counter that rides every message change, so a message the listener has not
  // acknowledged re-notifies even when it arrives again unchanged.
  let messageSeq = 0;

  // the scheduled messages that arrived while one was on screen, in the order they
  // arrived: the dialogs show one at a time, and acknowledging shows the next.
  let pendingMessages = [];

  // the code this client last offered the server, kept only so that an answer the
  // server accepts can be put back where it came from. a refused one is dropped.
  let offeredPin = null;

  const emit = (event) => store.setState(event);

  // — livefeed map plumbing —

  const saveMap = () => storage.writeLivefeedMap(instanceId, encodeMap(livefeedMap));

  const rebuildCategories = () => {
    categories = deriveCategories(config?.groups ?? {}, livefeedMap);
  };

  const sendMap = () => {
    if (livefeedMode === LivefeedMode.Online) socket.send('LFM', encodeMap(livefeedMap));
  };

  const cleanQueue = () => {
    callQueue = filterActive(callQueue, livefeedMap);

    if (call && !filterActive([call], livefeedMap).length) skip();
  };

  const clearHoldPriors = () => {
    priorToHoldSystem = null;
    priorToHoldTalkgroup = null;
  };

  function applyMapOptions(systemRef, talkgroupRef, options) {
    livefeedMap = toggleTalkgroupMap(livefeedMap, systemRef, talkgroupRef, options);

    const key = `${systemRef}/${talkgroupRef}`;
    if (avoidTimers.has(key)) {
      clearTimeoutImpl(avoidTimers.get(key));
      avoidTimers.delete(key);
    }

    const minutes = livefeedMap?.[systemRef]?.[talkgroupRef]?.minutes;
    if (typeof minutes === 'number') {
      avoidTimers.set(key, setTimeoutImpl(() => {
        avoidTimers.delete(key);
        livefeedMap = expireAvoid(livefeedMap, systemRef, talkgroupRef);
        rebuildCategories();
        saveMap();
        sendMap();
        emit({ map: livefeedMap, categories });
      }, minutes * 60 * 1000));
    }
  }

  // — playback —

  function play(next) {
    if (livefeedPaused || skipDelay) return;

    // a call handed in is one the listener asked to hear again; a call
    // from the queue is an arrival. only an arrival carries an alert tone.
    const arrival = !next?.audio;

    if (next?.audio) {
      if (call) stop({ emit: false });
      call = next;
    } else if (call) {
      return;
    } else {
      call = callQueue.shift();
    }

    if (!call?.audio) {
      call = null;
      return;
    }

    // the queue number is the operator's live reading: it moves the moment
    // the queue moves, and the number carried when a recording starts is
    // the queue as it stands then, counting calls that arrived during the
    // tone. only the recording waits on the tone; the queue never does.
    const liveQueue = () => (livefeedMode === LivefeedMode.Playback ? playbackQueueCount() : callQueue.length);

    emit({ queue: liveQueue() });

    const tone = arrival && livefeedMode === LivefeedMode.Online ? resolveAlertSequence(call, config) : undefined;

    const token = playbackToken;

    const start = () => {
      // a tone opens a window: the call can be skipped, stopped, taken out
      // of the selection, or left behind by the queue before its recording
      // begins. only the call the listener is still hearing starts one.
      if (token !== playbackToken) return;

      // the handle is kept for the stop funnel: a recording only goes silent
      // when its handle is stopped. the ended closure carries this play's
      // token so a silenced recording, whose ended a browser still fires on
      // a manual stop, cannot trigger the skip it was wired to.
      activeHandle = audio.playCall(call, {
        onEnded: () => {
          if (token === playbackToken) skip({ delay: true });
        },
      });

      emit({ call, queue: liveQueue() });
    };

    if (tone) audio.playOscillators(tone).then(start);
    else start();
  }

  function playbackQueueCount() {
    if (!playbackList) return 0;

    // while no call is playing, the number counts from the call the walk
    // last played: the walk is still at that call, and the number must not
    // read zero.
    const id = call?.id ?? callPrevious?.id;

    if (!id) return 0;

    return playbackQueueCountOf(playbackList, id);
  }

  function stop(options = {}) {
    // every action that ends a call moves this, so a recording waiting on
    // its tone knows it is no longer wanted.
    playbackToken += 1;

    if (activeHandle) {
      activeHandle.stop();
      activeHandle = null;
    }

    if (call) {
      callPrevious = call;
      call = null;
    }

    if (options.emit !== false) emit({ call: null });
  }

  function skip(options = {}) {
    const next = () => {
      if (livefeedMode === LivefeedMode.Playback) playbackNextCall();
      else play();
    };

    stop();

    if (options.delay) {
      skipDelay = setTimeoutImpl(() => {
        skipDelay = null;
        next();
      }, PLAYBACK_GAP_MS);
    } else {
      if (skipDelay) {
        clearTimeoutImpl(skipDelay);
        skipDelay = null;
      }
      next();
    }
  }

  function playbackNextCall() {
    if (call || livefeedMode !== LivefeedMode.Playback || !playbackList || playbackPending) return;

    const { count, options, results } = playbackList;
    const limit = options?.limit ?? results.length;
    const offset = options?.offset ?? 0;

    const index = results.findIndex((c) => c.id === callPrevious?.id);

    const refresh = () => {
      if (playbackRefreshing) {
        stopPlaybackMode();

        // Exhaustion always goes live: the retired playback-goes-live
        // option is gone, and the listener returns to the live feed.
        startLivefeed();
      } else {
        playbackRefreshing = true;
        searchCalls(playbackList.options);
      }
    };

    // playback walks toward the newest searched call in both sort orders,
    // running through the page and on to newer pages in the named direction.
    if (!results.length) {
      refresh();
    } else if (options?.sort === -1) {
      if (index < 0) {
        loadAndPlay(results[results.length - 1].id);
      } else if (index === 0) {
        if (offset < limit) refresh();
        else searchCalls({ ...options, offset: offset - limit });
      } else {
        loadAndPlay(results[index - 1].id);
      }
    } else if (index < 0) {
      loadAndPlay(results[0].id);
    } else if (index + 1 >= results.length) {
      if (offset < count - limit) searchCalls({ ...options, offset: offset + limit });
      else refresh();
    } else {
      loadAndPlay(results[index + 1].id);
    }
  }

  // — livefeed modes —

  function startLivefeed() {
    livefeedMode = LivefeedMode.Online;

    emit({ livefeedMode });

    socket.send('LFM', encodeMap(livefeedMap));
  }

  function stopLivefeed() {
    livefeedMode = LivefeedMode.Offline;

    callQueue = [];

    emit({ livefeedMode, queue: 0 });

    stop();

    socket.send('LFM', null);
  }

  function stopPlaybackMode() {
    livefeedMode = LivefeedMode.Offline;

    playbackRefreshing = false;

    callQueue = [];

    emit({ livefeedMode, queue: 0 });

    stop();
  }

  // — public use-cases —

  // A searched playback is a walk to the next searched call, and that walk ends
  // with the call the operator stopped; a call the live feed reached is only itself.
  function stopPlayingCall() {
    if (livefeedMode === LivefeedMode.Playback) {
      stopPlaybackMode();
      return;
    }

    stop();
  }

  function livefeed() {
    if (livefeedMode === LivefeedMode.Offline) startLivefeed();
    else if (livefeedMode === LivefeedMode.Online) stopLivefeed();
    else stopPlaybackMode();
  }

  function avoid(callRef) {
    const target = callRef ?? { system: call?.system ?? callPrevious?.system, talkgroup: call?.talkgroup ?? callPrevious?.talkgroup };
    if (target?.system === undefined) return false;

    clearHoldPriors();

    const options = nextAvoidStep({
      avoided: isAvoided(livefeedMap, target.system, target.talkgroup),
      minutes: avoidMinutes(livefeedMap, target.system, target.talkgroup),
    });

    applyMapOptions(target.system, target.talkgroup, options);

    if (livefeedMode !== LivefeedMode.Playback) cleanQueue();

    rebuildCategories();
    saveMap();
    sendMap();

    emit({ categories, holdSys: false, holdTg: false, map: livefeedMap, queue: callQueue.length });

    return isAvoided(livefeedMap, target.system, target.talkgroup);
  }

  // select-panel talkgroup press: the plain flip switches the talkgroup
  // on or off and clears any timed window the control bar's AVOID had
  // armed; the timed cycle belongs to the AVOID button alone.
  function toggleTalkgroup(systemRef, talkgroupRef) {
    clearHoldPriors();

    applyMapOptions(systemRef, talkgroupRef, {});

    if (livefeedMode !== LivefeedMode.Playback) cleanQueue();

    rebuildCategories();
    saveMap();
    sendMap();

    emit({ categories, holdSys: false, holdTg: false, map: livefeedMap, queue: callQueue.length });
  }

  function holdSystem(callRef) {
    const held = call ?? callPrevious;
    const target = callRef ?? { system: held?.system, talkgroup: held?.talkgroup };
    if (target?.system === undefined) return;

    if (priorToHoldSystem) {
      livefeedMap = priorToHoldSystem;
      priorToHoldSystem = null;
    } else {
      if (priorToHoldTalkgroup) holdTalkgroup();

      priorToHoldSystem = livefeedMap;
      livefeedMap = holdSystemMap(livefeedMap, target);

      if (livefeedMode !== LivefeedMode.Playback) cleanQueue();
    }

    rebuildCategories();
    saveMap();
    sendMap();

    emit({ categories, holdSys: !!priorToHoldSystem, holdTg: false, map: livefeedMap, queue: callQueue.length });
  }

  function holdTalkgroup(callRef) {
    const held = call ?? callPrevious;
    const target = callRef ?? { system: held?.system, talkgroup: held?.talkgroup };
    if (target?.system === undefined) return;

    if (priorToHoldTalkgroup) {
      livefeedMap = priorToHoldTalkgroup;
      priorToHoldTalkgroup = null;
    } else {
      if (priorToHoldSystem) holdSystem();

      priorToHoldTalkgroup = livefeedMap;
      livefeedMap = holdTalkgroupMap(livefeedMap, target);

      if (livefeedMode !== LivefeedMode.Playback) cleanQueue();
    }

    rebuildCategories();
    saveMap();
    sendMap();

    emit({ categories, holdSys: false, holdTg: !!priorToHoldTalkgroup, map: livefeedMap, queue: callQueue.length });
  }

  function toggleCategory(category) {
    clearHoldPriors();

    livefeedMap = toggleCategoryMap(livefeedMap, config?.systems ?? [], category);

    rebuildCategories();
    saveMap();
    sendMap();
    cleanQueue();

    emit({ categories, holdSys: false, holdTg: false, map: livefeedMap, queue: callQueue.length });
  }

  function toggleAll(status) {
    clearHoldPriors();

    livefeedMap = toggleAllMap(livefeedMap, status);

    rebuildCategories();
    saveMap();
    sendMap();
    cleanQueue();

    emit({ categories, holdSys: false, holdTg: false, map: livefeedMap, queue: callQueue.length });
  }

  // per-system ALL ON/OFF.
  function setSystemStatus(systemRef, status) {
    clearHoldPriors();

    livefeedMap = setSystemStatusMap(livefeedMap, systemRef, status);

    rebuildCategories();
    saveMap();
    sendMap();
    cleanQueue();

    emit({ categories, holdSys: false, holdTg: false, map: livefeedMap, queue: callQueue.length });
  }

  function pause(status = !livefeedPaused) {
    livefeedPaused = status;

    // suspending the playback context silences the recording in flight
    // mid-call and freezes its clock; the engine's re-arm gate keeps the
    // pause standing, and resuming continues where it stopped.
    if (status) audio.suspend();
    else {
      audio.resume();
      play();
    }

    emit({ pause: livefeedPaused });
  }

  function replay() {
    if (call?.audio) play(call);
    else if (callPrevious?.audio) play(callPrevious);
  }

  function loadAndPlay(id) {
    if (!id) return;

    if (skipDelay) {
      clearTimeoutImpl(skipDelay);
      skipDelay = null;
    }

    playbackPending = id;

    stop();

    if (livefeedMode === LivefeedMode.Offline) {
      livefeedMode = LivefeedMode.Playback;

      if (priorToHoldSystem) holdSystem();
      if (priorToHoldTalkgroup) holdTalkgroup();

      emit({ livefeedMode, playbackPending: id });
    } else if (livefeedMode === LivefeedMode.Playback) {
      emit({ playbackPending: id });
    }

    socket.send('CAL', `${id}`, 'play');
  }

  function download(id) {
    if (!id) return;

    socket.send('CAL', `${id}`, 'download');
  }

  function searchCalls(options) {
    socket.send('LCL', options);
  }

  function authenticate(pin) {
    // remember what this client offered, so that only an answer the server
    // accepts can be put back where the code came from
    offeredPin = pin;

    auth = nextAuthState(auth, { type: 'pin-submit' });
    emit({ auth });

    socket.send('PIN', btoa(pin));
  }

  // acknowledging is the listener saying it has seen the message: its identifier
  // becomes the device's cursor, and the message leaves the state. what is read is
  // what the page shows, so acknowledging keeps the newest message shown; with
  // nothing shown, acknowledging does nothing. the message shown next is the
  // device's own queue when it holds one — the dialogs show one at a time — and a
  // pull with the new cursor when it holds none, so every acknowledgment asks the
  // server for the next deliverable message.
  function acknowledgeMessage() {
    const shown = store.getState().message;

    if (!shown) return;

    saveMessageCursor(storage.local, shown.id);

    messageSeq += 1;

    emit({ message: null, messageSeq });

    if (pendingMessages.length > 0) {
      // The dialog the acknowledgment answers closes itself after the click, and a
      // queued message must not be rendered into it: the advance rides the next
      // turn of the loop, so the closed dialog makes room for the next one.
      setTimeoutImpl(() => {
        const next = pendingMessages.shift();

        if (!next) return;

        messageSeq += 1;

        emit({ message: next, messageSeq });
      }, 0);

      return;
    }

    socket.send('MSG', readMessageCursor(storage.local));
  }

  function beep(style) {
    const sequence = config?.keypadBeeps?.[style];
    if (sequence) return audio.playOscillators(sequence);

    return Promise.resolve();
  }

  // — socket message handling —

  function queue(incoming, options) {
    if (!incoming?.audio || livefeedMode === LivefeedMode.Offline) return;

    // defensive client-side mirror of the server's per-client livefeed
    // filter, same active-or-patched semantics as the queue drain; the
    // legacy client relied on the server alone.
    if (!filterActive([incoming], livefeedMap).length) return;

    callQueue = enqueue(callQueue, incoming, options);

    if (call || callQueue.length > 1 || livefeedPaused || skipDelay) {
      emit({ queue: livefeedMode === LivefeedMode.Online ? callQueue.length : playbackQueueCount() });
    } else {
      play();
    }
  }

  socket.subscribe((event) => {
    if (event.type === 'linked') {
      emit({ linked: true });

      // A fresh connection offers the code the person gave earlier, and this offer
      // spends it like any other: only an answer the server accepts puts it back,
      // so a code it refused is not offered again on the next reconnect.
      const pin = readPin(storage.local);

      if (pin) {
        clearPin(storage.local);
        authenticate(pin);
      }

      return;
    }

    if (event.type === 'unlinked') {
      emit({ linked: false });
      return;
    }

    if (event.type !== 'message') return;

    switch (event.command) {
      case 'CAL': {
        if (event.payload === null || event.payload === undefined) break;

        if (event.flag === 'download') {
          audio.download(transformCall(config, event.payload));
        } else if (event.flag === 'play' && event.payload.id === playbackPending) {
          playbackPending = undefined;
          queue(transformCall(config, event.payload), { priority: true });
        } else {
          queue(transformCall(config, event.payload));
        }
        break;
      }

      case 'CFG': {
        config = normalizeListenerConfig(event.payload);

        livefeedMap = rebuildMap(config.systems, decodeMap(storage.readLivefeedMap(instanceId)), categories);

        for (const timer of avoidTimers.values()) clearTimeoutImpl(timer);
        avoidTimers.clear();

        saveMap();
        rebuildCategories();

        // the config frame is the server accepting the code this client offered:
        // the accepted answer goes back into storage, where a refused one stays
        // spent and the next reconnect reaches the person instead of answering
        // with a code the server has already turned down.
        if (auth.status === 'authenticating' && offeredPin) {
          savePin(storage.local, offeredPin);
          offeredPin = null;
        }

        auth = nextAuthState(auth, { type: 'config' });

        if (livefeedMode === LivefeedMode.Online) startLivefeed();

        emit({ auth, categories, config, holdSys: !!priorToHoldSystem, holdTg: !!priorToHoldTalkgroup, map: livefeedMap });

        // the configuration is what makes this connection a listener, so this is the
        // moment the client asks for whatever it has not acknowledged yet: the cursor
        // it keeps, and the server answers with only what is newer than it.
        socket.send('MSG', readMessageCursor(storage.local));

        break;
      }

      case 'LCL': {
        playbackList = event.payload ?? null;

        // the store deep-compares slices, so an answer equal to the list
        // already on screen notifies nobody. the counter rides every answer so
        // the search panel's progress bar always learns the search ended,
        // for identical answers, empty pages, and bad payloads alike.
        playbackListSeq += 1;

        if (playbackList && Array.isArray(playbackList.results)) {
          playbackList.results = playbackList.results.map((c) => transformCall(config, c));
        } else if (playbackList) {
          playbackList = null;
        }

        emit({ playbackList, playbackListSeq });

        if (playbackList && livefeedMode === LivefeedMode.Playback) playbackNextCall();

        break;
      }

      case 'LSC':
        listeners = event.payload;
        emit({ listeners });
        break;

      case 'MAX':
        auth = nextAuthState(auth, { type: 'too-many' });
        emit({ auth });
        break;

      case 'MSG': {
        // the operator's message: shown only when it is newer than the cursor the
        // device acknowledged, so a message this device has already seen never comes
        // back. a frame that is not a well-formed message is ignored, the way a frame
        // matching no known command is.
        const arrival = event.payload;

        if (!arrival || typeof arrival !== 'object') break;

        const { id, text, notBefore } = arrival;

        if (!Number.isSafeInteger(id) || id <= 0) break;
        if (typeof text !== 'string' || text === '') break;

        // the window's opening, absent for a message that opens at once. a frame
        // that names one carries a whole number of milliseconds above the epoch,
        // and one carrying anything else is not a well-formed message.
        const scheduled = notBefore !== undefined && notBefore !== null;

        if (scheduled && (!Number.isSafeInteger(notBefore) || notBefore <= 0)) break;

        if (id <= readMessageCursor(storage.local)) break;

        // a scheduled message that arrives while one is on screen waits its turn:
        // the dialogs show one at a time, and acknowledging shows the next. the
        // message already on screen is the exception — a frame carrying it again
        // re-notifies, the way a re-arrival does for any message the listener has
        // not acknowledged.
        const onScreen = store.getState().message;

        if (scheduled && onScreen && onScreen.id !== id) {
          pendingMessages.push({ id, text });

          break;
        }

        messageSeq += 1;

        emit({ message: { id, text }, messageSeq });

        break;
      }

      case 'PIN': {
        // The server asks for the access code whenever it needs one, including on
        // a connection it has already authenticated and then reconfigured. A code
        // the person gave earlier answers that ask, and it is spent on it: read
        // and cleared in the same step, so the follow-up ask a refusal sends
        // finds nothing to offer a second time and reaches the prompt instead.
        const storedPin = readPin(storage.local);

        if (storedPin) {
          clearPin(storage.local);
          authenticate(storedPin);
          break;
        }

        auth = nextAuthState(auth, { type: 'pin-prompt' });
        emit({ auth });
        break;
      }

      case 'XPR':
        auth = nextAuthState(auth, { type: 'expired' });
        emit({ auth });
        break;

      case 'VER': {
        const data = event.payload;
        if (config && data !== null && typeof data === 'object') {
          if (typeof data.branding === 'string') config.branding = data.branding;
          if (typeof data.email === 'string') config.email = data.email;

          emit({ config });
        }
        break;
      }
    }
  });

  return {
    acknowledgeMessage,
    avoid,
    authenticate,
    beep,
    download,
    holdSystem,
    holdTalkgroup,
    livefeed,
    loadAndPlay,
    pause,
    play,
    replay,
    searchCalls,
    skip,
    stop,
    stopPlaybackMode,
    stopPlayingCall,
    setSystemStatus,
    toggleAll,
    toggleCategory,
    toggleTalkgroup,

    get auth() {
      return auth;
    },
    get call() {
      return call;
    },
    get callPrevious() {
      return callPrevious;
    },
    get callQueue() {
      return callQueue;
    },
    get categories() {
      return categories;
    },
    get config() {
      return config;
    },
    get listeners() {
      return listeners;
    },
    get livefeedMode() {
      return livefeedMode;
    },
    get livefeedPaused() {
      return livefeedPaused;
    },
    get livefeedMap() {
      return livefeedMap;
    },
    get holdSys() {
      return !!priorToHoldSystem;
    },
    get holdTg() {
      return !!priorToHoldTalkgroup;
    },
    get playbackList() {
      return playbackList;
    },
    get playbackPending() {
      return playbackPending;
    },
  };
}
