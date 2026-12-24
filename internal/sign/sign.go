// Package sign makes and checks the digital signatures embedded in PDF files:
// detached CMS SignedData in the CAdES baseline profile that PAdES builds on.
package sign

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // only to check old signatures made by other software
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"hash"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningTime   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
	oidSigningCertV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
	oidSHA1          = asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}
	oidSHA256        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA384        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	oidSHA512        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 3}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidECDSASHA256   = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
)

type algorithm struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type attribute struct {
	Type   asn1.ObjectIdentifier
	Values asn1.RawValue `asn1:"set"`
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

type signerInfo struct {
	Version         int
	SID             issuerAndSerial
	DigestAlgorithm algorithm
	SignedAttrs     asn1.RawValue `asn1:"optional,tag:0"`
	SigAlgorithm    algorithm
	Signature       []byte
	UnsignedAttrs   asn1.RawValue `asn1:"optional,tag:1"`
}

type signedData struct {
	Version          int
	DigestAlgorithms []algorithm `asn1:"set"`
	Content          struct {
		Type    asn1.ObjectIdentifier
		Content asn1.RawValue `asn1:"optional,explicit,tag:0"`
	}
	Certificates asn1.RawValue `asn1:"optional,tag:0"`
	CRLs         asn1.RawValue `asn1:"optional,tag:1"`
	SignerInfos  []signerInfo  `asn1:"set"`
}

type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"explicit,tag:0"`
}

// Identity is a private key with its certificate.
type Identity struct {
	Key  crypto.Signer
	Cert *x509.Certificate
}

// Generate creates a self-signed identity, valid for ten years.
func Generate(name, email, country string) (keyPEM, certPEM string, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	t := &x509.Certificate{
		SerialNumber: serial.Add(serial, big.NewInt(1)), Subject: pkix.Name{CommonName: name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment, BasicConstraintsValid: true,
	}
	if country != "" {
		t.Subject.Country = []string{country}
	}
	if email != "" && isASCII(email) {
		t.EmailAddresses = []string{email}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	if err != nil {
		return "", "", err
	}
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	return keyPEM, certPEM, nil
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 126 {
			return false
		}
	}
	return true
}

// Errors shown to the person pasting a certificate.
var (
	ErrKey      = errors.New("the private key could not be read")
	ErrCert     = errors.New("the certificate could not be read")
	ErrMismatch = errors.New("the private key does not belong to this certificate")
)

// ParseCert reads the first certificate in a PEM file.
func ParseCert(s string) (*x509.Certificate, error) {
	for rest := []byte(s); ; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			return nil, ErrCert
		}
		if b.Type == "CERTIFICATE" {
			c, err := x509.ParseCertificate(b.Bytes)
			if err != nil {
				return nil, ErrCert
			}
			return c, nil
		}
	}
}

// Load reads a key and certificate in PEM form and checks that they match.
func Load(keyPEM, certPEM string) (*Identity, error) {
	cert, err := ParseCert(certPEM)
	if err != nil {
		return nil, err
	}
	var key any
	for rest := []byte(keyPEM); key == nil; {
		var b *pem.Block
		if b, rest = pem.Decode(rest); b == nil {
			return nil, ErrKey
		}
		switch b.Type {
		case "RSA PRIVATE KEY":
			key, err = x509.ParsePKCS1PrivateKey(b.Bytes)
		case "EC PRIVATE KEY":
			key, err = x509.ParseECPrivateKey(b.Bytes)
		case "PRIVATE KEY":
			key, err = x509.ParsePKCS8PrivateKey(b.Bytes)
		}
		if err != nil {
			return nil, ErrKey
		}
	}
	switch k := key.(type) {
	case *rsa.PrivateKey:
		if !k.PublicKey.Equal(cert.PublicKey) {
			return nil, ErrMismatch
		}
		return &Identity{k, cert}, nil
	case *ecdsa.PrivateKey:
		if !k.PublicKey.Equal(cert.PublicKey) {
			return nil, ErrMismatch
		}
		return &Identity{k, cert}, nil
	}
	return nil, ErrKey
}

func set(values ...[]byte) asn1.RawValue {
	return asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSet, IsCompound: true, Bytes: bytes.Join(values, nil)}
}

// Sign returns a detached CMS signature over content.
func (id *Identity) Sign(content []byte) ([]byte, error) {
	sum := sha256.Sum256(content)
	certSum := sha256.Sum256(id.Cert.Raw)
	digest := algorithm{Algorithm: oidSHA256}

	var attrs [][]byte
	add := func(oid asn1.ObjectIdentifier, v any) error {
		val, err := asn1.Marshal(v)
		if err != nil {
			return err
		}
		b, err := asn1.Marshal(attribute{oid, set(val)})
		attrs = append(attrs, b)
		return err
	}
	type essCertIDv2 struct{ Hash []byte } // SHA-256 is the default algorithm
	type signingCertificateV2 struct{ Certs []essCertIDv2 }
	if err := errors.Join(
		add(oidContentType, oidData),
		add(oidMessageDigest, sum[:]),
		add(oidSigningCertV2, signingCertificateV2{[]essCertIDv2{{certSum[:]}}}),
	); err != nil {
		return nil, err
	}
	// DER sets are ordered by their encoding.
	for i := 1; i < len(attrs); i++ {
		for j := i; j > 0 && bytes.Compare(attrs[j], attrs[j-1]) < 0; j-- {
			attrs[j], attrs[j-1] = attrs[j-1], attrs[j]
		}
	}
	signed, err := asn1.Marshal(set(attrs...))
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(signed)
	sig, err := id.Key.Sign(rand.Reader, h[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	sigAlg := algorithm{Algorithm: oidRSA, Parameters: asn1.NullRawValue}
	if _, ok := id.Key.Public().(*ecdsa.PublicKey); ok {
		sigAlg = algorithm{Algorithm: oidECDSASHA256}
	}
	sd := signedData{
		Version: 1, DigestAlgorithms: []algorithm{digest},
		Certificates: asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: id.Cert.Raw},
		SignerInfos: []signerInfo{{
			Version: 1, SID: issuerAndSerial{asn1.RawValue{FullBytes: id.Cert.RawIssuer}, id.Cert.SerialNumber}, DigestAlgorithm: digest,
			SignedAttrs:  asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: bytes.Join(attrs, nil)},
			SigAlgorithm: sigAlg, Signature: sig,
		}},
	}
	sd.Content.Type = oidData
	inner, err := asn1.Marshal(sd)
	if err != nil {
		return nil, err
	}
	return asn1.Marshal(contentInfo{oidSignedData, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: inner}})
}

// Result describes the signature found in a file.
type Result struct {
	Valid   bool   // the file is exactly as it was signed
	Whole   bool   // the signature covers the entire file
	Signer  string // common name on the certificate
	Cert    *x509.Certificate
	Time    time.Time // claimed by the signer, zero if absent
	Problem string    // a short code: unsigned, altered, extended or unreadable
}

var (
	reRange = regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)
	reTime  = regexp.MustCompile(`/M\s*\(D:(\d{14})([Z+-])?(\d\d)?'?(\d\d)?`)
)

// Verify checks the last signature in a PDF.
func Verify(pdf []byte) Result {
	all := reRange.FindAllSubmatch(pdf, -1)
	if len(all) == 0 {
		return Result{Problem: "unsigned"}
	}
	var r [4]int
	for i := range r {
		v, err := strconv.Atoi(string(all[len(all)-1][i+1]))
		if err != nil {
			return Result{Problem: "unreadable"}
		}
		r[i] = v
	}
	n := len(pdf)
	if r[0] != 0 || r[1] <= 0 || r[1] >= r[2] || r[2] > n || r[3] < 0 || r[3] > n-r[2] {
		return Result{Problem: "altered"}
	}
	gap := pdf[r[1]:r[2]]
	if len(gap) < 4 || gap[0] != '<' || gap[len(gap)-1] != '>' {
		return Result{Problem: "altered"} // only the signature itself may be left out
	}
	raw, err := hex.DecodeString(strings.Join(strings.Fields(string(gap[1:len(gap)-1])), ""))
	if err != nil {
		return Result{Problem: "unreadable"}
	}
	content := append(append([]byte(nil), pdf[:r[1]]...), pdf[r[2]:r[2]+r[3]]...)
	res := verifyCMS(raw, content)
	res.Whole = r[2]+r[3] == n
	if res.Problem == "" && !res.Whole {
		res.Valid, res.Problem = false, "extended"
	}
	if res.Time.IsZero() {
		if m := reTime.FindSubmatch(pdf); m != nil {
			if t, err := time.Parse("20060102150405", string(m[1])); err == nil {
				if len(m[2]) == 1 && m[2][0] != 'Z' && len(m[3]) == 2 {
					h, _ := strconv.Atoi(string(m[3]))
					mn, _ := strconv.Atoi(string(m[4]))
					off := time.Duration(h)*time.Hour + time.Duration(mn)*time.Minute
					if m[2][0] == '+' {
						off = -off
					}
					t = t.Add(off)
				}
				res.Time = t
			}
		}
	}
	return res
}

func hashFor(oid asn1.ObjectIdentifier) (func() hash.Hash, crypto.Hash) {
	switch {
	case oid.Equal(oidSHA256):
		return sha256.New, crypto.SHA256
	case oid.Equal(oidSHA384):
		return sha512.New384, crypto.SHA384
	case oid.Equal(oidSHA512):
		return sha512.New, crypto.SHA512
	case oid.Equal(oidSHA1):
		return sha1.New, crypto.SHA1
	}
	return nil, 0
}

func verifyCMS(raw, content []byte) (res Result) {
	res.Problem = "unreadable"
	var ci contentInfo
	if _, err := asn1.Unmarshal(raw, &ci); err != nil || !ci.Type.Equal(oidSignedData) {
		return
	}
	var sd signedData
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil || len(sd.SignerInfos) != 1 {
		return
	}
	certs, err := x509.ParseCertificates(sd.Certificates.Bytes)
	if err != nil {
		return
	}
	si := sd.SignerInfos[0]
	for _, c := range certs {
		if c.SerialNumber.Cmp(si.SID.Serial) == 0 && bytes.Equal(c.RawIssuer, si.SID.Issuer.FullBytes) {
			res.Cert, res.Signer = c, c.Subject.CommonName
		}
	}
	newHash, algo := hashFor(si.DigestAlgorithm.Algorithm)
	if res.Cert == nil || newHash == nil {
		return
	}
	h := newHash()
	h.Write(content)
	digest := h.Sum(nil)
	toCheck := content
	if len(si.SignedAttrs.FullBytes) > 0 {
		matches := false
		for rest := si.SignedAttrs.Bytes; len(rest) > 0; {
			var a attribute
			if rest, err = asn1.Unmarshal(rest, &a); err != nil {
				return
			}
			switch {
			case a.Type.Equal(oidMessageDigest):
				var d []byte
				if _, err := asn1.Unmarshal(a.Values.Bytes, &d); err != nil {
					return
				}
				matches = bytes.Equal(d, digest)
			case a.Type.Equal(oidSigningTime):
				asn1.Unmarshal(a.Values.Bytes, &res.Time)
			}
		}
		if !matches {
			res.Problem = "altered"
			return
		}
		toCheck = append([]byte(nil), si.SignedAttrs.FullBytes...)
		toCheck[0] = 0x31 // signed as a SET, sent as [0]
	}
	h = newHash()
	h.Write(toCheck)
	sum := h.Sum(nil)
	ok := false
	switch pub := res.Cert.PublicKey.(type) {
	case *rsa.PublicKey:
		ok = rsa.VerifyPKCS1v15(pub, algo, sum, si.Signature) == nil
	case *ecdsa.PublicKey:
		ok = ecdsa.VerifyASN1(pub, sum, si.Signature)
	}
	if !ok {
		res.Problem = "altered"
		return
	}
	res.Valid, res.Problem = true, ""
	return
}
