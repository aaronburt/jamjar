//go:build !pagetest

package main

func places() (database, helper string, err error) {
	return databasePath, sandboxAddress, nil
}
