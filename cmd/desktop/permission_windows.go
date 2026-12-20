package main

import "errors"

const permissionFlag = "--ask-permission"

func askPermission(string) error {
	return errors.New(".start addresses aren't available on Windows yet")
}

func requestPermission(string) int { return 1 }

func darkMode() bool { return false }
