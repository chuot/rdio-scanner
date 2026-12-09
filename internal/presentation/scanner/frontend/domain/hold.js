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

// HOLD SYS / HOLD TG snapshot semantics: the caller keeps the pre-hold
// map as the restore snapshot; these functions only derive the held
// map.

export function holdSystemMap(map, call) {
  const held = {};

  for (const [sys, tgMap] of Object.entries(map)) {
    // intended legacy semantics: a fully inactive current system is
    // switched on as a whole. the legacy allOn test read object
    // truthiness and was always false.
    const allOff = Object.values(tgMap).every((lfm) => lfm.active !== true);

    held[sys] = {};
    for (const [tg, lfm] of Object.entries(tgMap)) {
      held[sys][tg] = {
        active: String(sys) === String(call.system) ? allOff || lfm.active === true : false,
      };
    }
  }

  return held;
}

export function holdTalkgroupMap(map, call) {
  const held = {};

  for (const [sys, tgMap] of Object.entries(map)) {
    held[sys] = {};
    for (const [tg] of Object.entries(tgMap)) {
      held[sys][tg] = {
        active: String(sys) === String(call.system) && String(tg) === String(call.talkgroup),
      };
    }
  }

  return held;
}
