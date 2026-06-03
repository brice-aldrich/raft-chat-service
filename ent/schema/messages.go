package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

type Message struct {
	ent.Schema
}

func (Message) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("uuid", uuid.UUID{}).Default(uuid.New).Unique(),
		field.String("name").MaxLen(100),
		field.String("content"),
		field.Time("created_at").Default(time.Now().UTC).Immutable(),
	}
}

func (Message) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("uuid"),
	}
}

func (Message) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("room", Room.Type).Ref("messages").Unique().Required(),
	}
}
