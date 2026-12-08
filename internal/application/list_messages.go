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

import (
	"context"

	"rdio-scanner/internal/domain"
)

// ListMessagesQuery is the operator's list: every message the server holds. The query carries
// nothing — the list reads the whole table, newest send first.
type ListMessagesQuery struct{}

// ListMessagesHandler is the list query's entry point.
type ListMessagesHandler struct {
	store *MessageStore
}

// NewListMessagesHandler returns the list handler over the given store.
func NewListMessagesHandler(store *MessageStore) *ListMessagesHandler {
	return &ListMessagesHandler{store: store}
}

// Handle returns every message the server holds, newest send first: upcoming and past alike,
// the groups the reader derives from the window instants.
func (handler *ListMessagesHandler) Handle(ctx context.Context, query ListMessagesQuery) ([]domain.Message, error) {
	return handler.store.List(ctx)
}
