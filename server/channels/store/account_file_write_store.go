// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package store

import "errors"

var ErrFileSearchPublication = errors.New("external file index publication is not fenced for account deletion")

var ErrFileWriteFenced = errors.New("file write is no longer admitted")
