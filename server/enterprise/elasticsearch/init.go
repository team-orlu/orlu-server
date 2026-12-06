// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// Modified by BeginBuddy, Inc. in 2026. See LICENSE.enterprise for license information.

package elasticsearch

import (
	"github.com/team-orlu/orlu-server/server/enterprise/elasticsearch/elasticsearch"
	"github.com/team-orlu/orlu-server/server/enterprise/elasticsearch/opensearch"

	"github.com/team-orlu/orlu-server/server/channels/app"
	"github.com/team-orlu/orlu-server/server/channels/app/platform"
	ejobs "github.com/team-orlu/orlu-server/server/einterfaces/jobs"
	"github.com/team-orlu/orlu-server/server/platform/services/searchengine"
	"github.com/team-orlu/orlu-server/server/public/model"
)

func init() {
	platform.RegisterElasticsearchInterface(func(s *platform.PlatformService) searchengine.SearchEngineInterface {
		if *s.Config().ElasticsearchSettings.Backend == model.ElasticsearchSettingsESBackend {
			return &elasticsearch.ElasticsearchInterfaceImpl{Platform: s}
		}
		return &opensearch.OpensearchInterfaceImpl{Platform: s}
	})
	app.RegisterJobsElasticsearchIndexerInterface(func(s *app.Server) ejobs.IndexerJobInterface {
		if *s.Config().ElasticsearchSettings.Backend == model.ElasticsearchSettingsESBackend {
			return &elasticsearch.ElasticsearchIndexerInterfaceImpl{Server: s}
		}
		return &opensearch.OpensearchIndexerInterfaceImpl{Server: s}
	})
	app.RegisterJobsElasticsearchAggregatorInterface(func(s *app.Server) ejobs.ElasticsearchAggregatorInterface {
		if *s.Config().ElasticsearchSettings.Backend == model.ElasticsearchSettingsESBackend {
			return &elasticsearch.ElasticsearchAggregatorInterfaceImpl{Server: s}
		}
		return &opensearch.OpensearchAggregatorInterfaceImpl{Server: s}
	})
}
