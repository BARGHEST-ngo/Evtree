package evtree

import (
	"bytes"
	"crypto"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/digitorus/timestamp"
)

const DefaultTSA = "https://freetsa.org/tsr"

var DefaultTSAs = []string{
	"http://timestamp.digicert.com",
	"http://timestamp.sectigo.com",
	"http://timestamp.globalsign.com/tsa/r6advanced1",
	"http://time.certum.pl",
	DefaultTSA,
}

var tsaClient = &http.Client{Timeout: 10 * time.Second}

func TimestampAny(bag *Acquisition, tsaURLs ...string) error {
	if len(tsaURLs) == 0 {
		tsaURLs = DefaultTSAs
	}
	var errs []error
	for _, url := range tsaURLs {
		err := Timestamp(bag, url)
		if err == nil {
			return nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", url, err))
	}
	return errors.Join(errs...)
}

func Timestamp(bag *Acquisition, tsaURL string) error {
	hash := bag.Root.Hash

	req, err := timestamp.CreateRequest(bytes.NewReader(hash[:]), &timestamp.RequestOptions{
		Hash:         crypto.SHA256,
		Certificates: true,
	})
	if err != nil {
		return fmt.Errorf("creating timestamp request: %w", err)
	}

	resp, err := tsaClient.Post(tsaURL, "application/timestamp-query", bytes.NewReader(req))
	if err != nil {
		return fmt.Errorf("sending timestamp request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("TSA returned status %d", resp.StatusCode)
	}

	token, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading timestamp response: %w", err)
	}

	ts, err := timestamp.ParseResponse(token)
	if err != nil {
		return fmt.Errorf("parsing timestamp response: %w", err)
	}

	digestedHash := sha256.Sum256(hash[:])
	if !bytes.Equal(ts.HashedMessage, digestedHash[:]) {
		return fmt.Errorf("TSA response hash does not match bag root hash")
	}

	bag.TimestampToken = token
	bag.TimestampedAt = ts.Time
	return nil
}

func VerifyTimestamp(bag Acquisition) error {
	if bag.TimestampToken == nil {
		return fmt.Errorf("bag has no timestamp token")
	}

	ts, err := timestamp.ParseResponse(bag.TimestampToken)
	if err != nil {
		return fmt.Errorf("parsing timestamp token: %w", err)
	}

	hash := bag.Root.Hash
	digestedHash := sha256.Sum256(hash[:])
	if !bytes.Equal(ts.HashedMessage, digestedHash[:]) {
		return fmt.Errorf("timestamp hash does not match bag root hash")
	}

	return nil
}
