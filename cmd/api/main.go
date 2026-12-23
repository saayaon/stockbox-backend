// Command api runs the Stockbox REST API.
//
//	api serve                                  run the HTTP server
//	api migrate                                apply database migrations
//	api admin create --phone N --name "Name"   create an admin and print a temporary password
//	api keygen                                 print a new JWT signing key
//
// Every command takes -config (default configs/config.yaml, or $CONFIG_PATH). The database
// URL, username and password and the JWT signing key come from the environment; see
// .env.example.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/saayaon/stockbox-backend/internal/config"
	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/modules/user"
	"github.com/saayaon/stockbox-backend/internal/platform/database"
	"github.com/saayaon/stockbox-backend/internal/platform/logger"
	"github.com/saayaon/stockbox-backend/internal/repository/postgres"
	"github.com/saayaon/stockbox-backend/internal/server"
	"github.com/saayaon/stockbox-backend/migrations"
)

const usage = `usage:
  api serve   [-config configs/config.yaml]
  api migrate [-config configs/config.yaml]
  api admin create -phone <number> -name <name> [-config configs/config.yaml]
  api keygen`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing command\n%s", usage)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		return serve(ctx, args[1:])
	case "migrate":
		return migrate(ctx, args[1:])
	case "admin":
		if len(args) < 2 || args[1] != "create" {
			return fmt.Errorf("unknown admin command\n%s", usage)
		}
		return createAdmin(ctx, args[2:])
	case "keygen":
		return keygen()
	case "-h", "--help", "help":
		fmt.Println(usage)
		return nil
	}
	return fmt.Errorf("unknown command %q\n%s", args[0], usage)
}

// env is everything a command needs: the configuration, the logger, an open database and,
// for commands that serve or use a service, the wired server.
type env struct {
	cfg    *config.Config
	log    *slog.Logger
	db     *database.DB
	server *server.Server
}

func (e *env) close() {
	if e.db != nil {
		e.db.Close()
	}
}

// bootstrap loads the configuration, opens the database and applies migrations. It wires
// the server when withServer is set, which needs the JWT signing key.
func bootstrap(ctx context.Context, path string, withServer bool) (*env, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, err
	}
	log := logger.New(cfg.Logging.Level, cfg.Logging.Format)
	db, err := postgres.Connect(ctx, cfg.Database)
	if err != nil {
		return nil, err
	}
	e := &env{cfg: cfg, log: log, db: db}
	if cfg.Database.RunMigrations || !withServer {
		if err := database.Migrate(ctx, db, migrations.FS, log); err != nil {
			e.close()
			return nil, err
		}
	}
	if withServer {
		srv, err := server.New(cfg, log, db)
		if err != nil {
			e.close()
			return nil, err
		}
		e.server = srv
	}
	return e, nil
}

func configFlag(fs *flag.FlagSet) *string {
	return fs.String("config", config.Path(), "path to the configuration file")
}

func serve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	path := configFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := bootstrap(ctx, *path, true)
	if err != nil {
		return err
	}
	defer e.close()
	return e.server.Run(ctx)
}

func migrate(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	path := configFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := bootstrap(ctx, *path, false)
	if err != nil {
		return err
	}
	e.close()
	fmt.Println("migrations applied")
	return nil
}

func createAdmin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("admin create", flag.ContinueOnError)
	path := configFlag(fs)
	phone := fs.String("phone", "", "admin's mobile number")
	name := fs.String("name", "Admin", "admin's name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *phone == "" {
		return fmt.Errorf("-phone is required")
	}
	e, err := bootstrap(ctx, *path, true)
	if err != nil {
		return err
	}
	defer e.close()
	if !e.cfg.Database.RunMigrations {
		if err := database.Migrate(ctx, e.db, migrations.FS, e.log); err != nil {
			return err
		}
	}
	res, err := e.server.Users.Create(ctx, 0, user.CreateInput{Phone: *phone, Name: *name, Role: domain.RoleAdmin})
	if err != nil {
		return err
	}
	fmt.Printf("admin created: id=%d phone=%s\ntemporary password: %s\nThe admin must change it at first sign-in.\n",
		res.User.ID, res.User.Phone, res.TemporaryPassword)
	return nil
}

func keygen() error {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(seed))
	return nil
}
