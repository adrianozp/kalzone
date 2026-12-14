package remediator

import (
	"crypto/subtle"
	"io"
	"log"
	"net/http"
)

const maxAlertBody = 1 << 20

type Offerer interface {
	Offer(g Group) bool
}

type Webhook struct {
	secret string
	queue  Offerer
}

func NewWebhook(secret string, queue Offerer) Webhook {
	return Webhook{secret: secret, queue: queue}
}

func (w Webhook) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if !w.authorized(r) {
		http.Error(rw, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxAlertBody))
	if err != nil {
		http.Error(rw, "unreadable body", http.StatusBadRequest)
		return
	}
	group, firing, err := ParseGrafana(body)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusBadRequest)
		return
	}
	rw.WriteHeader(w.accept(group, firing))
}

func (w Webhook) authorized(r *http.Request) bool {
	want := []byte("Bearer " + w.secret)
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) == 1
}

func (w Webhook) accept(group Group, firing bool) int {
	if !firing {
		return http.StatusOK
	}
	if !w.queue.Offer(group) {
		log.Printf("alert group %s is already handled, queued or recent", group.Key)
		return http.StatusOK
	}
	log.Printf("alert group %s queued", group.Key)
	return http.StatusAccepted
}
