CREATE TABLE IF NOT EXISTS OrluPlugins (
    Id varchar(26) PRIMARY KEY,
    ManifestId varchar(255) NOT NULL UNIQUE,
    Manifest jsonb NOT NULL,
    Status varchar(32) NOT NULL,
    Secret varchar(128) NOT NULL DEFAULT '',
    BotUserId varchar(26) NOT NULL UNIQUE,
    CreatorId varchar(26) NOT NULL,
    CreateAt bigint NOT NULL,
    UpdateAt bigint NOT NULL,
    FailingSince bigint NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS OrluPluginSettings (
    PluginId varchar(26) NOT NULL,
    TeamId varchar(26) NOT NULL DEFAULT '',
    Key varchar(255) NOT NULL,
    Value text NOT NULL DEFAULT '',
    PRIMARY KEY (PluginId, TeamId, Key)
);

CREATE TABLE IF NOT EXISTS OrluPluginDeliveries (
    Id varchar(26) PRIMARY KEY,
    PluginId varchar(26) NOT NULL,
    Payload jsonb NOT NULL,
    Attempts int NOT NULL DEFAULT 0,
    NextAttemptAt bigint NOT NULL,
    Status varchar(16) NOT NULL,
    CreateAt bigint NOT NULL,
    UpdateAt bigint NOT NULL
);
-- concurrentIndex:ignore the table is created in this migration and is still empty, so there is no DML to block
CREATE INDEX IF NOT EXISTS idx_orlu_plugin_deliveries_pending ON OrluPluginDeliveries(NextAttemptAt) WHERE Status='pending';
-- concurrentIndex:ignore the table is created in this migration and is still empty, so there is no DML to block
CREATE INDEX IF NOT EXISTS idx_orlu_plugin_deliveries_plugin ON OrluPluginDeliveries(PluginId);

CREATE TABLE IF NOT EXISTS OrluPluginDialogs (
    Id varchar(26) PRIMARY KEY,
    PluginId varchar(26) NOT NULL,
    URL text NOT NULL,
    ExpireAt bigint NOT NULL
);
