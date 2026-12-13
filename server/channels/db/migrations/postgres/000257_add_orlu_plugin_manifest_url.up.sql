-- 새로고침할 때 매니페스트를 다시 가져올 주소.
ALTER TABLE OrluPlugins ADD COLUMN IF NOT EXISTS ManifestURL varchar(2048) NOT NULL DEFAULT '';
