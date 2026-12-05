package domain

import "errors"

// Sentinel errors dari layer repository agar service independen dari driver SQL.
var ErrNotFound = errors.New("record tidak ditemukan")
