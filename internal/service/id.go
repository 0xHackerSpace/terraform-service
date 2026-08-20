package service

import "github.com/google/uuid"

// defaultIDGenerator produces random UUIDv4 identifiers. uuid is already in
// Fiber's dependency tree, so requiring it directly adds no module to the build.
func defaultIDGenerator() string { return uuid.NewString() }
