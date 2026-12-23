package components

import (
	"strings"

	"crucible/internal/remote"
)

// A first connection to an unchanged saved profile can remember the
// approved certificate. A replacement identity must never inherit a key.
func (r *RemoteSection) canSaveTrust() bool {
	p := r.selected()
	return r.review != nil && p.ID != "" && p.Certificate == "" && p.Remote == r.review.Server &&
		p.Name == strings.TrimSpace(r.name.Text()) && r.workflow == r.profiles.Workflow(p) &&
		!r.forget && r.secret.Text() == ""
}

func (r *RemoteSection) cancelReview() {
	r.review = nil
	r.secret.SetText("")
}

func (r *RemoteSection) approveServer(review *remote.CertificateReview) {
	if review == nil || review != r.review || review.Server != r.config() {
		return
	}
	save := r.canSaveTrust()
	r.review = nil
	cfg := review.Server
	if save {
		// Rebind the secure-store entry only after explicit approval. Keep
		// the old entry usable if committing the new one fails.
		credential := r.credential(cfg)
		cfg.Certificate = review.Certificate
		p := r.selected()
		r.prepareProfile(p, cfg, p.Name, r.workflow, credential, true)
		return
	}
	r.certificate, r.certificateURL = review.Certificate, cfg.URL
	if cfg.Certificate != "" {
		r.secret.SetText("")
		r.message = "New certificate selected. Enter your credential again if required, then update the connection."
		return
	}
	r.start()
}
