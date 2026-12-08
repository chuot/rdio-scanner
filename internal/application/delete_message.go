// Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>

package application

import "context"

// DeleteMessageCommand is the operator's delete: the identifier of the message to remove.
type DeleteMessageCommand struct {
	ID int64
}

// DeleteMessageResult is what a delete carries back: whether a row was removed. Deleting what
// is not there removes nothing, and the caller answers that with its own not-found.
type DeleteMessageResult struct {
	Removed bool
}

// DeleteMessageHandler is the delete command's entry point.
type DeleteMessageHandler struct {
	store *MessageStore
}

// NewDeleteMessageHandler returns the delete handler over the given store.
func NewDeleteMessageHandler(store *MessageStore) *DeleteMessageHandler {
	return &DeleteMessageHandler{store: store}
}

// Handle carries the delete to the store, which cancels the message's scheduled delivery, if
// any, and removes its row for good.
func (handler *DeleteMessageHandler) Handle(ctx context.Context, command DeleteMessageCommand) (DeleteMessageResult, error) {
	return handler.store.Delete(ctx, command)
}
