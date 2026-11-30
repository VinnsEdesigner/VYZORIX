// SPDX-License-Identifier: Apache-2.0
package storage

import "database/sql"

// noopStep is a historical step whose DDL is already covered by another step or a
// table CREATE; it exists so the ledger keeps the step ID.
func noopStep(*sql.Tx) error { return nil }
