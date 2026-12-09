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

// Playback/listening queue.

export function enqueue(queue, call, options = {}) {
  return options.priority ? [call, ...queue] : [...queue, call];
}

export function shift(queue) {
  const [next, ...rest] = queue;
  return [next, rest];
}

export function clearQueue() {
  return [];
}

// keeps calls whose talkgroup, or one of its patches, is active.
// patches are resolved across all systems because talkgroup refs are
// globally unique; the legacy queue looked only in the call's own
// system and missed cross-system patches.
export function filterActive(queue, livefeedMap) {
  const isActive = (sys, tg) => livefeedMap?.[sys]?.[tg]?.active === true;

  return queue.filter((call) => {
    if (isActive(call.system, call.talkgroup)) return true;

    return (call.patches ?? []).some((patch) =>
      Object.values(livefeedMap ?? {}).some((tgMap) => tgMap?.[patch]?.active === true));
  });
}

// calls left to play, from the reference up to the newest row of the
// fetched page; the page's total and offset say what the filters left.
export function playbackQueueCount(list, callId) {
  const index = list.results.findIndex((call) => call.id === callId);
  if (index < 0) return 0;

  const offset = list.options?.offset ?? 0;

  const remaining = list.options?.sort === -1
    ? offset + index + 1
    : list.count - offset - index;

  return remaining > 0 ? remaining : 0;
}
