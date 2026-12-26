package factories

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/enums"
	"app/models"
)

var ReportArtifact = factory.New(func(fake *factory.Faker) models.ReportArtifact {
	id := uuid.MustParse(fake.UUID())
	sum := sha256.Sum256([]byte(id.String()))
	now := fake.Now()
	expiresAt := now.Add(30 * 24 * time.Hour)

	return models.ReportArtifact{
		UUID:   id,
		Type:   enums.ReportTypeContributionRegister,
		Format: enums.ReportFormatPdf,
		Filters: db.NewJSON(map[string]any{
			"date_from": date.Of(date.FirstOfMonth(now)).String(),
			"date_to":   date.Of(date.LastOfMonth(now)).String(),
		}),
		FilterHash: hex.EncodeToString(sum[:]),
		Disk:       "local",
		Path:       "reports/factory/" + id.String() + ".pdf",
		Filename:   "report.pdf",
		MimeType:   "application/pdf",
		Size:       100,
		ExpiresAt:  &expiresAt,
	}
})
