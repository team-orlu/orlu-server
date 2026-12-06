// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.txt for license information.

package platform

import (
	"time"

	"github.com/team-orlu/orlu-server/server/platform/services/cache"
)

const LinkCacheSize = 10000
const LinkCacheDuration = 1 * time.Hour

var linkCache = cache.NewLRU(&cache.CacheOptions{
	Size: LinkCacheSize,
})

func PurgeLinkCache() error {
	return linkCache.Purge()
}

func LinkCache() cache.Cache {
	return linkCache
}
