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

// Category tri-state derivation and toggle semantics: categories
// derive from the config groups map, label to systems to talkgroups;
// tag categories exist as a toggle type matching talkgroup tag
// labels.

export function deriveCategories(groupsMap, livefeedMap) {
  const categories = Object.keys(groupsMap ?? {}).map((label) => {
    const systems = groupsMap[label];

    const allOff = Object.keys(systems).every((sys) =>
      systems[sys].every((tg) => livefeedMap?.[sys]?.[tg]?.active !== true));

    const allOn = Object.keys(systems).every((sys) =>
      systems[sys].every((tg) => livefeedMap?.[sys]?.[tg]?.active === true));

    const status = allOff ? 'off' : allOn ? 'on' : 'partial';

    return { label, status, type: 'group' };
  });

  categories.sort((a, b) => a.label.localeCompare(b.label));
  return categories;
}

// pressing an on category deactivates all its talkgroups; pressing an
// off or partial category activates all its talkgroups. affected
// entries get their timed-avoid minutes cleared to 0.
export function toggleCategory(map, systems, category) {
  const next = {};
  for (const [sys, tgMap] of Object.entries(map)) {
    next[sys] = {};
    for (const [tg, lfm] of Object.entries(tgMap)) {
      next[sys][tg] = { active: lfm.active, ...(lfm.minutes !== undefined ? { minutes: lfm.minutes } : {}) };
    }
  }

  const active = category.status !== 'on';

  for (const system of systems ?? []) {
    for (const talkgroup of system.talkgroups ?? []) {
      const lfm = next?.[system.id]?.[talkgroup.id];
      if (!lfm) continue;

      const affected =
        (category.type === 'group' && (talkgroup.groups ?? []).includes(category.label)) ||
        (category.type === 'tag' && talkgroup.tag === category.label);

      if (affected) {
        lfm.minutes = 0;
        lfm.active = active;
      }
    }
  }

  return next;
}
