package sign_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/totti786/bayanat/internal/doc"
	"github.com/totti786/bayanat/internal/pdf"
	"github.com/totti786/bayanat/internal/sign"
)

func signed(t *testing.T, id *sign.Identity) []byte {
	t.Helper()
	b, err := pdf.Write(doc.Render(doc.Sample("classic", "ar", nil)), pdf.Options{Signature: &pdf.Signature{Name: "شركة النور", Reason: "Issued", Sign: id.Sign}})
	if err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("SIGN_OUT"); p != "" { // for checking with other tools
		os.WriteFile(p, b, 0o644)
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	key, cert, err := sign.Generate("شركة النور", "a@noor.example", "SA")
	if err != nil {
		t.Fatal(err)
	}
	id, err := sign.Load(key, cert)
	if err != nil {
		t.Fatal(err)
	}
	b := signed(t, id)
	r := sign.Verify(b)
	if !r.Valid || !r.Whole || r.Signer != "شركة النور" || time.Since(r.Time).Abs() > time.Minute {
		t.Fatalf("%+v", r)
	}
	// Any change inside the signed bytes, or anything added after them, shows.
	bad := bytes.Clone(b)
	bad[len(bad)/2] ^= 1
	if r := sign.Verify(bad); r.Valid {
		t.Error("a changed byte went unnoticed")
	}
	if r := sign.Verify(append(bytes.Clone(b), "\n% extra"...)); r.Valid || r.Problem != "extended" {
		t.Errorf("added bytes: %+v", r)
	}
	if r := sign.Verify([]byte("%PDF-1.7 nothing here")); r.Problem != "unsigned" {
		t.Errorf("unsigned: %+v", r)
	}
}

func TestEllipticKeys(t *testing.T) {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "EC"}, NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, k.Public(), k)
	kb, _ := x509.MarshalPKCS8PrivateKey(k)
	id, err := sign.Load(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})), string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	if r := sign.Verify(signed(t, id)); !r.Valid {
		t.Errorf("%+v", r)
	}
}

func TestMismatchedPair(t *testing.T) {
	k1, _, _ := sign.Generate("a", "", "")
	_, c2, _ := sign.Generate("b", "", "")
	if _, err := sign.Load(k1, c2); !errors.Is(err, sign.ErrMismatch) {
		t.Errorf("err = %v", err)
	}
	if _, err := sign.Load("nonsense", c2); !errors.Is(err, sign.ErrKey) {
		t.Errorf("err = %v", err)
	}
}

// Invoices signed by the original JavaScript app are kept as they are and must
// still verify.
func TestOriginalSignature(t *testing.T) {
	b, err := os.ReadFile("testdata/original-app.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if r := sign.Verify(b); !r.Valid || r.Signer != "Signed Co" {
		t.Errorf("%+v", r)
	}
	b[5000] ^= 1
	if r := sign.Verify(b); r.Valid {
		t.Error("tampering went unnoticed")
	}
}
