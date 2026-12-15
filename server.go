package main

import (
	"auth-server/ent"
	_ "auth-server/ent/runtime" // registers hooks and privacy policies
	"auth-server/graph"
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

const defaultPort = "8082"

func main() {
	_ = godotenv.Load()

	if len(os.Getenv("JWT_SECRET")) < 32 {
		log.Fatal("JWT_SECRET is missing or too short: set it in .env")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	dsn, err := databaseURL()
	if err != nil {
		log.Fatal(err)
	}

	client, err := ent.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.Schema.Create(ctx); err != nil {
		log.Fatalf("failed to run schema migration: %v", err)
	}

	srv := handler.New(graph.NewExecutableSchema(graph.Config{
		Resolvers: &graph.Resolver{Client: client},
	}))
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.GET{})
	srv.AddTransport(transport.POST{})

	http.Handle("/", playground.Handler("GraphQL playground", "/query"))
	http.Handle("/query", graph.AuthMiddleware(srv))

	log.Printf("server running at http://localhost:%s/", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

// databaseURL builds the PostgreSQL URL from DB_* variables. net/url escapes
// special characters, so a password like "p@ss word" still works.
func databaseURL() (string, error) {
	var missing []string
	get := func(key string) string {
		v := os.Getenv(key)
		if v == "" {
			missing = append(missing, key)
		}
		return v
	}
	host, port := get("DB_HOST"), get("DB_PORT")
	user, password, name := get("DB_USER"), get("DB_PASSWORD"), get("DB_NAME")
	if len(missing) > 0 {
		return "", fmt.Errorf("missing environment variables: %s (copy .env.example to .env)", strings.Join(missing, ", "))
	}
	sslmode := os.Getenv("DB_SSLMODE")
	if sslmode == "" {
		sslmode = "disable"
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + name,
		RawQuery: url.Values{"sslmode": {sslmode}}.Encode(),
	}
	return u.String(), nil
}
