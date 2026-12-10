// Package emailsettings holds the shared encoding of the email settings
// definition column used by the dialect statements.
package emailsettings

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// definition is what the definition column stores. Its JSON names are the
// wire names, so a stored definition reads like the login config's `email`.
type definition struct {
	Provider domain.EmailProvider `json:"provider"`
	From     string               `json:"from"`
	APIKey   string               `json:"api_key,omitempty"`
	SMTP     *domain.EmailSMTP    `json:"smtp,omitempty"`
}

// MarshalDefinition encodes a revision's content for the definition column.
func MarshalDefinition(s *domain.EmailSettings) ([]byte, error) {
	if s == nil {
		return nil, domain.ErrInternal(errors.New("email settings revision is nil"))
	}
	return json.Marshal(definition{Provider: s.Provider, From: s.From, APIKey: s.APIKey, SMTP: s.SMTP})
}

// ToDomain builds a revision from its row.
func ToDomain(projectID, id string, createdAt time.Time, raw []byte) (*domain.EmailSettings, error) {
	var def definition
	if err := json.Unmarshal(raw, &def); err != nil {
		return nil, err
	}
	return &domain.EmailSettings{
		ProjectID: projectID,
		ID:        id,
		Provider:  def.Provider,
		From:      def.From,
		APIKey:    def.APIKey,
		SMTP:      def.SMTP,
		CreatedAt: createdAt.UTC(),
	}, nil
}
