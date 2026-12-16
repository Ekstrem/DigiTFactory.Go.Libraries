package domainrejected

import (
	_ "database/sql"                                                      // want "QG-001/QG-107 subset.*database/sql"
	_ "example.com/orders/adapter"                                        // want "QG-001/QG-107 subset.*orders/adapter"
	_ "example.com/orders/api"                                            // want "QG-001/QG-107 subset.*orders/api"
	_ "example.com/orders/application"                                    // want "QG-001/QG-107 subset.*orders/application"
	_ "example.com/orders/commands"                                       // want "QG-001/QG-107 subset.*orders/commands"
	_ "example.com/orders/domainservices"                                 // want "QG-001/QG-107 subset.*orders/domainservices"
	_ "example.com/orders/httpapi"                                        // want "QG-001/QG-107 subset.*orders/httpapi"
	_ "example.com/orders/infrastructure"                                 // want "QG-001/QG-107 subset.*orders/infrastructure"
	_ "example.com/orders/persistence"                                    // want "QG-001/QG-107 subset.*orders/persistence"
	_ "example.com/orders/queries"                                        // want "QG-001/QG-107 subset.*orders/queries"
	_ "example.com/orders/storage"                                        // want "QG-001/QG-107 subset.*orders/storage"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"    // want "QG-001/QG-107 subset.*commandrepository"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/eventbus"             // want "QG-001/QG-107 subset.*eventbus"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/queryrepository"      // want "QG-001/QG-107 subset.*queryrepository"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository" // want "QG-001/QG-107 subset.*seedworks/repository"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	_ "github.com/gocql/gocql" // want "QG-001/QG-107 subset.*gocql"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5"           // want "QG-001/QG-107 subset.*pgx/v5"
	_ "github.com/redis/go-redis/v9"      // want "QG-001/QG-107 subset.*go-redis/v9"
	_ "github.com/segmentio/kafka-go"     // want "QG-001/QG-107 subset.*kafka-go"
	_ "go.mongodb.org/mongo-driver/mongo" // want "QG-001/QG-107 subset.*mongo-driver/mongo"
	_ "google.golang.org/grpc"            // want "QG-001/QG-107 subset.*grpc"
	_ "io"                                // want "QG-001/QG-107 subset.*io"
	_ "net"                               // want "QG-001/QG-107 subset.*net"
	_ "net/http"                          // want "QG-001/QG-107 subset.*net/http"
	_ "os"                                // want "QG-001/QG-107 subset.*os"
)

type Order struct{}

func (*Order) ID() uuid.UUID                   { return uuid.Nil }
func (*Order) Version() int64                  { return 1 }
func (*Order) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (*Order) CommandName() string             { return "order.reject" }
func (*Order) SubjectName() string             { return "order" }
func (*Order) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = (*Order)(nil)
