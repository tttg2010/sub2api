package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// RegistrationAgreementAcceptance is the immutable audit record created when a
// user accepts the registration agreement.
type RegistrationAgreementAcceptance struct {
	ent.Schema
}

func (RegistrationAgreementAcceptance) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "registration_agreement_acceptances"},
	}
}

func (RegistrationAgreementAcceptance) Fields() []ent.Field {
	return []ent.Field{
		field.Int64("user_id"),
		field.String("agreement_revision").MaxLen(128).NotEmpty(),
		field.Time("accepted_at").SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
		field.String("ip_address").MaxLen(64).Default(""),
		field.String("user_agent").MaxLen(1024).Default(""),
		field.Time("created_at").Immutable().Default(time.Now).SchemaType(map[string]string{dialect.Postgres: "timestamptz"}),
	}
}

func (RegistrationAgreementAcceptance) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user", User.Type).
			Ref("registration_agreement_acceptances").
			Field("user_id").
			Required().
			Unique(),
	}
}

func (RegistrationAgreementAcceptance) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "agreement_revision").Unique(),
		index.Fields("agreement_revision"),
		index.Fields("created_at"),
	}
}
