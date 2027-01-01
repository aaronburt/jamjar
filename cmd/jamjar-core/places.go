//go:build !pagetest

package main

func places() (database, helper, web string, err error) {
	return databasePath, sandboxAddress, webAddress, nil
}
