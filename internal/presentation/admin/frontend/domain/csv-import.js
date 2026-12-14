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

// admin tools CSV import: split lines, strip quotes, split on /[",]*,/ (sic),
// keep rows whose first column is numeric, dedupe by first column.

export function parseCsv(text) {
  return text
    .split(/\n|\r\n/)
    .map((row) => row.replace(/^"|"$/g, '').split(/"*,"*/))
    .filter((row) => row && /^[0-9]+$/.test(row[0]))
    .filter((row, idx, arr) => arr.findIndex((a) => a[0] === row[0]) === idx);
}

function nextId(collection) {
  return (collection ?? []).reduce((prev, cur) => (typeof cur.id === 'number' && cur.id >= prev ? cur.id + 1 : prev), 1);
}

// the two talkgroups file layouts, in the source projects' own words: each
// entry carries the style's id, its label, and the column positions of the
// five fields the import reads — id, label, name, tag, group, in that order.
// The first entry is the default, so a caller naming no style reads today's
// radio reference layout.
export const TALKGROUP_CSV_STYLES = [
  { id: 'radio-reference', label: 'Radio Reference', columns: [0, 2, 4, 5, 6] },
  { id: 'trunk-recorder', label: 'Trunk Recorder', columns: [0, 3, 4, 5, 6] },
];

function talkgroupColumns(styleId) {
  return (TALKGROUP_CSV_STYLES.find((style) => style.id === styleId) ?? TALKGROUP_CSV_STYLES[0]).columns;
}

// imported talkgroups are prepended: the last CSV row lands first; missing groups
// and tags get the next free id. The style picks which columns feed the five
// fields; the rows stay raw until read here.
export function importTalkgroups(config, system, rows, styleId) {
  const next = structuredClone(config);
  const target = next.systems.find((s) => s.id === system.id);

  next.groups = next.groups ?? [];
  next.tags = next.tags ?? [];

  const [idCol, labelCol, nameCol, tagCol, groupCol] = talkgroupColumns(styleId);

  for (const row of rows) {
    const group = row[groupCol];
    if (group && !next.groups.find((g) => g.label === group)) {
      next.groups.push({ id: nextId(next.groups), label: group });
    }

    const tag = row[tagCol];
    if (tag && !next.tags.find((t) => t.label === tag)) {
      next.tags.push({ id: nextId(next.tags), label: tag });
    }
  }

  for (const row of rows) {
    const groupId = next.groups.find((g) => g.label === row[groupCol])?.id;
    const tagId = next.tags.find((t) => t.label === row[tagCol])?.id;

    target.talkgroups = target.talkgroups ?? [];
    target.talkgroups.unshift({
      talkgroupRef: +row[idCol],
      label: row[labelCol],
      name: row[nameCol],
      groupIds: groupId ? [groupId] : [],
      tagId,
    });
  }

  return next;
}

// Columns: 0 unitRef, 1 label. Units are appended with 1-based order.
export function importUnits(config, system, rows) {
  const next = structuredClone(config);
  const target = next.systems.find((s) => s.id === system.id);

  const units = rows.map((row, idx) => ({
    unitRef: +row[0],
    label: row[1],
    order: idx + 1,
  }));

  target.units = (target.units ?? []).concat(units);

  return next;
}
