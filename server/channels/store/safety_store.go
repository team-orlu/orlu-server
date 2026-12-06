// Copyright (c) 2026-present BeginBuddy, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package store

import "errors"

var ErrUserBlock = errors.New("direct communication unavailable")

var ErrSafetyReviewForbidden = errors.New("system administrator required for safety review")
var ErrSafetySelfSuspension = errors.New("reviewer cannot suspend their own account")
var ErrSafetyRateLimited = errors.New("safety report submission limit reached")
