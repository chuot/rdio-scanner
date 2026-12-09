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

// dirwatch row rules: required, duplicate and network directory, extension, mask
// tokens, delay, frequency, conditional system and talkgroup rules. No DOM.

export const DIRWATCH_TYPES = ['default', 'dsdplus', 'sdr-trunk', 'trunk-recorder'];

export const DIRWATCH_MASK_TOKENS = [
  '#DATE',
  '#GROUP',
  '#HZ',
  '#KHZ',
  '#MHZ',
  '#SITE',
  '#SITELBL',
  '#SYS',
  '#SYSLBL',
  '#TAG',
  '#TG',
  '#TGAFS',
  '#TGHZ',
  '#TGKHZ',
  '#TGLBL',
  '#TGMHZ',
  '#TIME',
  '#UNIT',
  '#UNITLBL',
  '#ZTIME',
];

// token matching is a substring check: #SYSLBL satisfies #SYS.
export function maskHasToken(mask, token) {
  return String(mask ?? '').includes(token);
}

// empty passes; a non-empty extension is alphanumeric only.
export function validExtension(value) {
  if (typeof value !== 'string' || !value.length) return true;

  return /^[0-9a-zA-Z]+$/.test(value);
}

// empty, network (backslash), and duplicated directories are invalid; allRows
// counts the row itself, so a duplicate counts as more than one occurrence.
export function validDirectory(value, allRows) {
  if (typeof value !== 'string' || !value.length) return false;

  if (value.startsWith('\\')) return false;

  return (allRows ?? []).filter((row) => row.directory === value).length <= 1;
}

// the server clamps every stored delay to 1440, below this section's 2000 floor:
// no value passes both rules, so the loader applies the 2000 floor on load and a
// saved row reads valid and unchanged. A watch with no frequency answers as 0, the
// value its reader leaves it at, and the key is dropped beside that clamp: a row no
// operator set a frequency on loads without one and saves without one.
export function normalizeDirwatchRow(row) {
  const normalized = { ...row };

  if (typeof normalized.delay === 'number') normalized.delay = Math.max(2000, normalized.delay);

  if (normalized.frequency === 0) delete normalized.frequency;

  return normalized;
}

// field to message map, empty when the row is valid; texts are fixed and shown.
export function validateDirwatchRow(row, allRows = [row]) {
  const errors = {};
  const rows = allRows ?? [row];

  if (!row.directory) errors.directory = 'Directory is required';
  else if (row.directory.startsWith('\\')) errors.directory = 'Incompatible network folder';
  else if (rows.filter((other) => other.directory === row.directory).length > 1) errors.directory = 'Directory is already defined';

  if (!validExtension(row.extension)) errors.extension = 'Invalid extension';

  // only string masks are checked: an absent mask passes, and so does an empty
  // string — the value a watch with no mask stores, which the server runs as a watch
  // taking every file of its extension. A mask an operator typed that names no known
  // token is still refused.
  if (typeof row.mask === 'string' && row.mask !== '' && !DIRWATCH_MASK_TOKENS.some((token) => maskHasToken(row.mask, token))) errors.mask = 'Invalid mask';

  // 0 is the value an unset frequency answers as, so it is a watch with no frequency
  // rather than a bad one; a negative number is a typed value the rule refuses.
  if (typeof row.frequency === 'number' && row.frequency < 0) errors.frequency = 'Invalid frequency';

  if (typeof row.delay === 'number' && row.delay < 2000) errors.delay = 'Delay value cannot be less than 2000 milliseconds.';

  // exempt for the tag-parsing types or an id token in the mask; otherwise a null
  // is required; an absent value passes through.
  const idsExempt = ['dsdplus', 'sdr-trunk', 'trunk-recorder'].includes(row.type);

  if (!idsExempt && (row.systemId === null || row.systemId === '') && !maskHasToken(row.mask, '#SYS')) errors.systemId = 'System is required';

  if (!idsExempt && (row.talkgroupId === null || row.talkgroupId === '') && !maskHasToken(row.mask, '#TG')) errors.talkgroupId = 'Talkgroup is required';

  return errors;
}
