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

// Livefeed map: per-listener talkgroup activation state, held as
// system to talkgroup to { active, minutes? }, and carried on the wire
// and in storage as system to talkgroup to boolean. all operations are
// immutable: the prior-to-hold snapshot must survive hold toggling.

export const STORAGE_KEY_LEGACY = 'rdio-scanner';
export const STORAGE_KEY_LFM = 'rdio-scanner-lfm';

export function storageKey(instanceId) {
  return `${STORAGE_KEY_LFM}-${instanceId}`;
}

export function legacyStorageKey() {
  return STORAGE_KEY_LEGACY;
}

export function encodeMap(map) {
  const encoded = {};
  for (const [sys, tgMap] of Object.entries(map)) {
    encoded[sys] = {};
    for (const [tg, lfm] of Object.entries(tgMap)) encoded[sys][tg] = lfm.active;
  }
  return encoded;
}

export function decodeMap(encoded) {
  const map = {};
  for (const [sys, tgMap] of Object.entries(encoded ?? {})) {
    map[sys] = {};
    for (const [tg, active] of Object.entries(tgMap)) map[sys][tg] = { active };
  }
  return map;
}

function cloneEntry(lfm) {
  const entry = { active: lfm.active };
  if (lfm.minutes !== undefined) entry.minutes = lfm.minutes;
  return entry;
}

export function cloneMap(map) {
  const next = {};
  for (const [sys, tgMap] of Object.entries(map)) {
    next[sys] = {};
    for (const [tg, lfm] of Object.entries(tgMap)) next[sys][tg] = cloneEntry(lfm);
  }
  return next;
}

// options: { status?, minutes? }: status forces the new active state,
// minutes arms a timed avoid.
export function toggleTalkgroup(map, systemRef, talkgroupRef, options = {}) {
  const next = cloneMap(map);
  const lfm = next?.[systemRef]?.[talkgroupRef];
  if (!lfm) return next;

  lfm.minutes = undefined;
  lfm.active = typeof options.status === 'boolean' ? options.status : !lfm.active;
  if (typeof options.minutes === 'number') lfm.minutes = options.minutes;

  return next;
}

export function toggleSystem(map, systemRef) {
  const next = cloneMap(map);
  for (const [tg, lfm] of Object.entries(next?.[systemRef] ?? {})) {
    lfm.minutes = undefined;
    lfm.active = !lfm.active;
  }
  return next;
}

export function setSystemStatus(map, systemRef, status) {
  const next = cloneMap(map);
  for (const lfm of Object.values(next?.[systemRef] ?? {})) {
    lfm.minutes = undefined;
    lfm.active = status;
  }
  return next;
}

export function toggleAll(map, status) {
  const next = cloneMap(map);
  for (const tgMap of Object.values(next)) {
    for (const lfm of Object.values(tgMap)) {
      lfm.minutes = undefined;
      lfm.active = status;
    }
  }
  return next;
}

export function isAvoided(map, systemRef, talkgroupRef) {
  return map?.[systemRef]?.[talkgroupRef]?.active !== true;
}

export function avoidMinutes(map, systemRef, talkgroupRef) {
  return map?.[systemRef]?.[talkgroupRef]?.minutes ?? 0;
}

export function isPatched(map, call) {
  return isAvoided(map, call.system, call.talkgroup) &&
    (call.patches ?? []).some((tg) => map?.[call.system]?.[tg]?.active === true);
}

// reconciles the stored map with the config: entries that still exist
// are kept, new talkgroups default to active unless a category
// containing them is off, entries gone from the config are dropped.
export function rebuildMap(systems, storedMap, categories) {
  const map = {};
  for (const system of systems ?? []) {
    map[system.id] = {};
    for (const talkgroup of system.talkgroups ?? []) {
      const stored = storedMap?.[system.id]?.[talkgroup.id];
      if (stored) {
        map[system.id][talkgroup.id] = cloneEntry(stored);
        continue;
      }

      const group = categories.find((cat) => (talkgroup.groups ?? []).includes(cat.label));
      const tag = categories.find((cat) => cat.label === talkgroup.tag);
      const active = !(group?.status === 'off' || tag?.status === 'off');
      map[system.id][talkgroup.id] = { active };
    }
  }
  return map;
}
