//go:build !unix

package main

import "errors"

func private() {}

func stepDown(as, dir string) error { return errors.New("RUN_AS works on Unix only") }
