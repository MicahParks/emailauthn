//go:build !integration

package postgres

func enterTx() func() { return func() {} }

func checkAcquire() {}

func AssertNoTransaction(string) {}
