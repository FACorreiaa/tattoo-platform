// Package bootstrap embeds the cluster-level SQL that runs as a superuser before migrations.
package bootstrap

import _ "embed"

// RolesSQL creates the app_owner and app_runtime roles. It is idempotent.
//
//go:embed roles.sql
var RolesSQL string
