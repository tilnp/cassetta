// Package web breaks a rule: only cmd/ imports the SQLite implementation.
package web

import _ "github.com/tilnp/cassetta/internal/persistence/sqlite"
