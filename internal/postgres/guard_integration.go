//go:build integration

package postgres

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

var inTx sync.Map

func goroutineID() uint64 {
	var buf [32]byte
	n := runtime.Stack(buf[:], false)
	field, _, _ := strings.Cut(strings.TrimPrefix(string(buf[:n]), "goroutine "), " ")
	id, err := strconv.ParseUint(field, 10, 64)
	if err != nil {
		panic("postgres: read the goroutine ID: " + err.Error())
	}
	return id
}

func enterTx() func() {
	id := goroutineID()
	depth, _ := inTx.LoadOrStore(id, new(int))
	*depth.(*int)++
	return func() {
		if *depth.(*int)--; *depth.(*int) == 0 {
			inTx.Delete(id)
		}
	}
}

func holdsTx() bool {
	_, ok := inTx.Load(goroutineID())
	return ok
}

func checkAcquire() {
	if holdsTx() {
		panic("postgres: a pool connection was acquired while this goroutine holds a transaction; use the transaction's queries, or do the work before or after it")
	}
}

func AssertNoTransaction(what string) {
	if holdsTx() {
		panic(fmt.Sprintf("postgres: %s while this goroutine holds a transaction", what))
	}
}
