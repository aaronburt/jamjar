//go:build pagetest

package main

import (
	"errors"
	"os"
)

const (
	testDatabaseVariable = "JAMJAR_TEST_DATABASE"
	testSandboxVariable  = "JAMJAR_TEST_SANDBOX"
)

func places() (database, helper string, err error) {
	database, helper = os.Getenv(testDatabaseVariable), os.Getenv(testSandboxVariable)
	if database == "" || helper == "" {
		return "", "", errors.New("a core built for the page's tests needs " + testDatabaseVariable + " and " + testSandboxVariable)
	}
	return database, helper, nil
}
