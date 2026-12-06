package sources

import (
	"github.com/team-orlu/orlu-server/server/third_party/morph/models"
)

type Source interface {
	Migrations() (migrations []*models.Migration)
}
