package events

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/ClickHouse/ch-go/proto"
)

func TestNativeBlocksSurviveARoundTrip(t *testing.T) {
	batch := NewColumns()
	batch.Append(&Event{SiteID: 7, Name: PageView, Timestamp: time.Unix(1765400000, 0), Path: "/", Country: "DE", City: "Munich", Vitals: TTFB, TTFBMillis: 182, Props: Props{}})
	batch.Append(&Event{
		SiteID: 7, Name: Purchase, Timestamp: time.Unix(1765400001, 0), VisitStart: time.Unix(1765400000, 0), Firsts: FirstPurchase, Currency: "EUR", ValueCents: 1700,
		Lines: []Line{{SKU: "A", Quantity: 2, PriceCents: 500}, {SKU: "C", Variant: "L", Quantity: 1, PriceCents: 700}},
		Props: Props{"placement": "footer"}, Stock: OutOfStock, Consent: Full, Device: Mobile,
	})

	original := encode(t, batch)
	restored := NewColumns()
	if err := restored.DecodeNative(proto.NewReader(bytes.NewReader(nil))); err == nil {
		t.Fatal("decoding nothing succeeded")
	}
	if err := restored.DecodeNative(proto.NewReader(bytes.NewReader(original))); err != nil {
		t.Fatal(err)
	}

	if restored.Rows() != 2 {
		t.Fatalf("rows = %d, want 2", restored.Rows())
	}
	if again := encode(t, restored); !bytes.Equal(again, original) {
		t.Fatal("re-encoded block differs from the original")
	}
}

func TestNativeBlocksFromAnotherSchemaAreRefused(t *testing.T) {
	var buf proto.Buffer
	buf.PutInt(1)
	buf.PutString("site_id")
	buf.PutString("UInt64")

	err := NewColumns().DecodeNative(proto.NewReader(bytes.NewReader(buf.Buf)))
	if !errors.Is(err, ErrSchemaMismatch) {
		t.Fatalf("err = %v, want ErrSchemaMismatch", err)
	}
}

func TestResetEmptiesTheBatchForReuse(t *testing.T) {
	batch := NewColumns()
	batch.Append(&Event{SiteID: 1, Name: PageView, Lines: []Line{{SKU: "A"}}})
	batch.Reset()

	if batch.Rows() != 0 {
		t.Fatalf("rows after reset = %d", batch.Rows())
	}
	for _, col := range batch.Input() {
		if col.Data.Rows() != 0 {
			t.Errorf("%s keeps %d rows", col.Name, col.Data.Rows())
		}
	}
}

func encode(t *testing.T, batch *Columns) []byte {
	t.Helper()
	var buf proto.Buffer
	if err := batch.EncodeNative(&buf); err != nil {
		t.Fatal(err)
	}

	return bytes.Clone(buf.Buf)
}
