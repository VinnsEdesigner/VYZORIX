// Command elevationcheck is a temporary live probe: it reads the dev database with the
// real grant repository and asks the real evaluator whether a user holds shell.execute.
// It is not part of the product surface and is removed after the live check.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	_ "github.com/mattn/go-sqlite3"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/permission"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

func main() {
	db, err := sql.Open("sqlite3", os.Getenv("CHECK_DB"))
	if err != nil {
		panic(err)
	}
	defer func() { _ = db.Close() }()

	repo := storage.NewGrantRepository(db)
	grants, err := repo.ListEffective(context.Background(), os.Getenv("CHECK_USER_ID"), os.Getenv("CHECK_ORG_ID"))
	if err != nil {
		panic(err)
	}

	role := os.Getenv("CHECK_ROLE")
	ok := permission.NewEvaluator(role, grants).Grants(permission.ActionShell, "devices:*")
	fmt.Printf("HAS_SHELL=%t GRANTS=%d\n", ok, len(grants))
}
