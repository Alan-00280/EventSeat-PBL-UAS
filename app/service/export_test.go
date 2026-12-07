package service

import (
	"context"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
)

// SetRelayTxOnceForTest menyuntikkan runner transaksi tiruan pada unit test
// tanpa menambah interface buatan di package repository.
func SetRelayTxOnceForTest(r *OutboxRelay, fn func(context.Context, func(repository.DBTX) error) error) {
	r.withTxOnce = fn
}

// SetWorkerTxOnceForTest menyuntikkan runner transaksi tiruan pada unit test
// tanpa menambah interface buatan di package repository.
func SetWorkerTxOnceForTest(w *NotificationWorker, fn func(context.Context, func(repository.DBTX) error) error) {
	w.withTxOnce = fn
}
