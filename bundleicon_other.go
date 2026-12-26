//go:build !darwin || server

package main

import "github.com/aluedtke7/cloudCommander/internal/settings"

func setBundleIcon(settings.Icon, bool) {}
