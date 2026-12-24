package web

import (
	"io"

	"github.com/totti786/bayanat/internal/sign"
)

const maxVerify = 20 << 20

func shareVerify(c *req) error {
	sh, err := c.shared()
	if err != nil {
		return err
	}
	if c.cookie(langCookie) == "" {
		c.Loc.Lang = letterLang(sh.inv)
	}
	data := map[string]any{"I": sh.inv, "Org": sh.org, "Token": c.r.PathValue("token")}
	if sh.inv.SignedAt != nil {
		b, err := c.s.db.SignedPDF(c.ctx, sh.inv.ID)
		if err != nil {
			return err
		}
		data["Result"] = sign.Verify(b)
	}
	return c.renderBare("verify", data)
}

func verifyPage(c *req) error { return c.renderBare("verify", map[string]any{}) }

// uploadedPDF reads the file someone wants checked.
func (c *req) uploadedPDF() (sign.Result, bool) {
	if c.r.ParseMultipartForm(1<<20) != nil {
		return sign.Result{}, false
	}
	defer c.r.MultipartForm.RemoveAll()
	f, _, err := c.r.FormFile("file")
	if err != nil {
		return sign.Result{}, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxVerify+1))
	if err != nil || len(b) > maxVerify || len(b) < 5 || string(b[:5]) != "%PDF-" {
		return sign.Result{}, false
	}
	return sign.Verify(b), true
}

func verifyFile(c *req) error {
	r, ok := c.uploadedPDF()
	if !ok {
		c.status = 422
		return c.renderBare("verify", map[string]any{"Bad": true})
	}
	return c.renderBare("verify", map[string]any{"Result": r})
}

func verifyAPI(c *req) error {
	r, ok := c.uploadedPDF()
	if !ok {
		return c.json(400, map[string]any{"valid": false, "error": "Upload a PDF file of up to 20 MB as \"file\""})
	}
	out := map[string]any{"valid": r.Valid, "signerName": r.Signer}
	if !r.Time.IsZero() {
		out["signingTime"] = r.Time
	}
	if r.Problem != "" {
		out["error"] = map[string]string{"unsigned": "No signature found in this PDF", "altered": "The file was changed after it was signed",
			"extended": "Something was added after the file was signed", "unreadable": "The signature could not be read"}[r.Problem]
	}
	return c.json(200, out)
}
