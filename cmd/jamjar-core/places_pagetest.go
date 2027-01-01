//go:build pagetest

package main

import (
	"errors"
	"os"
)

const (
	testDatabaseVariable = "JAMJAR_TEST_DATABASE"
	testSandboxVariable  = "JAMJAR_TEST_SANDBOX"
	testWebVariable      = "JAMJAR_TEST_WEB"
)

func places() (database, helper, web string, err error) {
	database, helper, web = os.Getenv(testDatabaseVariable), os.Getenv(testSandboxVariable), os.Getenv(testWebVariable)
	if database == "" || helper == "" || web == "" {
		return "", "", "", errors.New("a core built for the page's tests needs " + testDatabaseVariable + ", " + testSandboxVariable + " and " + testWebVariable)
	}
	return database, helper, web, nil
}
