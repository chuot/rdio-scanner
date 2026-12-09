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

// admin password change validation:
// current and new password required, new at least 8, confirmation matches.

export function validatePasswordChange({ currentPassword, newPassword, verifyNewPassword } = {}) {
  const errors = {};

  if (!currentPassword) errors.currentPassword = 'Current password is required';

  if (!newPassword) errors.newPassword = 'New password is required';
  else if (newPassword.length < 8) errors.newPassword = 'Password is too short';

  if (!verifyNewPassword) errors.verifyNewPassword = 'New password verification is required';

  if (newPassword && verifyNewPassword && newPassword !== verifyNewPassword) errors.passwordMismatch = "Passwords don't match";

  return Object.keys(errors).length ? errors : null;
}
