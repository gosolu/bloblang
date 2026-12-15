// Copyright 2025 Redpanda Data, Inc.

// Package bloblang provides high level APIs for registering custom Bloblang
// plugins, as well as for parsing and executing Bloblang mappings.
//
// All built-in pure and IO Bloblang functions and methods are automatically
// registered in the global environment when this package is imported.
//
// Plugins can either be registered globally, and will be accessible to any
// mapping parsed from the global environment, or they can be registered as
// part of an isolated environment.
package bloblang
