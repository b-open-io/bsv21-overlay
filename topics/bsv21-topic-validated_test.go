package topics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/bsv-blockchain/go-overlay-services/pkg/core/engine"
	"github.com/bsv-blockchain/go-sdk/chainhash"
	"github.com/bsv-blockchain/go-sdk/overlay"
	"github.com/bsv-blockchain/go-sdk/script"
	"github.com/bsv-blockchain/go-sdk/transaction"
)

const (
	testTopic = "tm_test"
	testToken = "1111111111111111111111111111111111111111111111111111111111111111_0"
)

var errStorage = errors.New("storage failure")

// appliedStorage only answers whether a transaction was already processed.
type appliedStorage struct {
	engine.Storage
	applied map[chainhash.Hash]bool
	err     error
}

func (s *appliedStorage) DoesAppliedTransactionExist(_ context.Context, tx *overlay.AppliedTransaction) (bool, error) {
	if tx.Topic != testTopic {
		return false, fmt.Errorf("unexpected topic %s", tx.Topic)
	}
	return s.applied[*tx.Txid], s.err
}

func transferScript(t *testing.T, amount int) *script.Script {
	t.Helper()
	s := &script.Script{}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.AppendOpcodes(script.Op0, script.OpIF))
	must(s.AppendPushData([]byte("ord")))
	must(s.AppendOpcodes(script.Op1))
	must(s.AppendPushData([]byte("application/bsv-20")))
	must(s.AppendOpcodes(script.Op0))
	must(s.AppendPushData([]byte(fmt.Sprintf(`{"p":"bsv-20","op":"transfer","id":"%s","amt":"%d"}`, testToken, amount))))
	must(s.AppendOpcodes(script.OpENDIF))
	return s
}

func transfer(t *testing.T, amount int, sources ...*transaction.Transaction) *transaction.Transaction {
	t.Helper()
	tx := transaction.NewTransaction()
	if len(sources) == 0 {
		tx.AddInput(&transaction.TransactionInput{SourceTXID: &chainhash.Hash{byte(amount)}, UnlockingScript: &script.Script{}})
	}
	for _, source := range sources {
		tx.AddInput(&transaction.TransactionInput{SourceTXID: source.TxID(), SourceTransaction: source, UnlockingScript: &script.Script{}})
	}
	tx.AddOutput(&transaction.TransactionOutput{Satoshis: 1, LockingScript: transferScript(t, amount)})
	return tx
}

func TestIdentifyAdmissibleOutputsUnadmittedSource(t *testing.T) {
	first, second := transfer(t, 5), transfer(t, 7)

	for _, tc := range []struct {
		name          string
		amount        int
		previousCoins []uint32
		applied       []*transaction.Transaction
		storageErr    error
		wantMissing   bool
		wantAdmit     []uint32
		wantRetain    []uint32
	}{
		{name: "unseen source is missing", amount: 5, previousCoins: []uint32{1}, wantMissing: true, wantRetain: []uint32{}},
		{name: "rejected source carries no tokens", amount: 12, previousCoins: []uint32{1}, applied: []*transaction.Transaction{first}, wantRetain: []uint32{1}},
		{name: "valid inputs still count", amount: 7, previousCoins: []uint32{1}, applied: []*transaction.Transaction{first}, wantAdmit: []uint32{0}, wantRetain: []uint32{1}},
		{name: "all sources rejected", amount: 1, applied: []*transaction.Transaction{first, second}},
		{name: "all sources admitted", amount: 12, previousCoins: []uint32{0, 1}, wantAdmit: []uint32{0}, wantRetain: []uint32{0, 1}},
		{name: "storage error is returned", amount: 5, previousCoins: []uint32{1}, storageErr: errStorage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storage := &appliedStorage{applied: map[chainhash.Hash]bool{}, err: tc.storageErr}
			for _, tx := range tc.applied {
				storage.applied[*tx.TxID()] = true
			}
			child := transfer(t, tc.amount, first, second)
			beef := &transaction.Beef{Version: transaction.BEEF_V2, Transactions: map[chainhash.Hash]*transaction.BeefTx{}}
			for _, tx := range []*transaction.Transaction{first, second, child} {
				if _, err := beef.MergeTransaction(tx); err != nil {
					t.Fatal(err)
				}
			}
			beefBytes, err := beef.AtomicBytes(child.TxID())
			if err != nil {
				t.Fatal(err)
			}

			tm := NewBsv21ValidatedTopicManager(testTopic, storage, []string{testToken})
			admit, err := tm.IdentifyAdmissibleOutputs(context.Background(), beefBytes, tc.previousCoins)

			if tc.storageErr != nil {
				if !errors.Is(err, tc.storageErr) {
					t.Fatalf("got %v, want %v", err, tc.storageErr)
				}
				return
			}
			var missing *MissingInputError
			if errors.As(err, &missing) != tc.wantMissing || (err != nil && !tc.wantMissing) {
				t.Fatalf("got error %v, want missing input: %v", err, tc.wantMissing)
			}
			if tc.wantMissing {
				if !missing.MissingTxID.IsEqual(first.TxID()) {
					t.Fatalf("wrong missing source %s", missing.MissingTxID)
				}
				return
			}
			if !slices.Equal(admit.OutputsToAdmit, tc.wantAdmit) || !slices.Equal(admit.CoinsToRetain, tc.wantRetain) {
				t.Fatalf("admit %v retain %v, want %v and %v", admit.OutputsToAdmit, admit.CoinsToRetain, tc.wantAdmit, tc.wantRetain)
			}
		})
	}
}
