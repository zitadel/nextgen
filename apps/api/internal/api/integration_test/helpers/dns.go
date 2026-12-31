//go:build postgres_integration || sqlite_integration

package helpers

import (
	"context"
	"net"
	"sync"
)

// DNS is a name server of TXT records. Its zero value holds none.
type DNS struct {
	txt sync.Map // fully qualified name -> []string
}

// SetTXT makes name, without a final dot, hold the records.
func (d *DNS) SetTXT(name string, records ...string) {
	d.txt.Store(name+".", records)
}

// LookupTXT implements [service.TXTResolver].
func (d *DNS) LookupTXT(_ context.Context, name string) ([]string, error) {
	records, ok := d.txt.Load(name)
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	return records.([]string), nil
}
