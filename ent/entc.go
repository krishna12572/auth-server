//go:build ignore

// entc.go runs Ent code generation with the entgql extension (Ent + gqlgen
// integration, https://entgo.io/docs/graphql/). Run it with "go generate ./..."
// or "make generate"; it is excluded from normal builds by the build tag above.
package main

import (
	"log"

	"entgo.io/contrib/entgql"
	"entgo.io/ent/entc"
	"entgo.io/ent/entc/gen"
)

func main() {
	ex, err := entgql.NewExtension(
		// Write the GraphQL types for the Ent schema (User) to graph/ent.graphqls.
		entgql.WithSchemaGenerator(),
		entgql.WithSchemaPath("../graph/ent.graphqls"),
		// Keep gqlgen.yml's autobind and model mappings in sync with Ent.
		entgql.WithConfigPath("../gqlgen.yml"),
		// No Relay Node interface: it would add a public node(id) query that
		// returns any user by ID without authentication. Only "me" is exposed.
		entgql.WithRelaySpec(false),
	)
	if err != nil {
		log.Fatalf("creating entgql extension: %v", err)
	}
	err = entc.Generate("./schema", &gen.Config{
		// The privacy feature makes Ent enforce the Policy() of each schema.
		Features: []gen.Feature{gen.FeaturePrivacy},
	}, entc.Extensions(ex))
	if err != nil {
		log.Fatalf("running ent codegen: %v", err)
	}
}
