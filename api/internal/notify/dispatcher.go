package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"kakilima/api/internal/geo"
	"kakilima/api/internal/store"
)

// Payload is the JSON the service worker receives. It carries the shop name
// and a coarse distance, never coordinates.
type Payload struct {
	Type       string `json:"type"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	VendorCode string `json:"vendor_code,omitempty"`
	URL        string `json:"url"`
	Tag        string `json:"tag"`
	ProbeID    string `json:"probe_id,omitempty"`
	SentAt     string `json:"sent_at,omitempty"`
	ReceiptURL string `json:"receipt_url,omitempty"`
}

// Sender delivers one encrypted push message.
type Sender interface {
	Send(ctx context.Context, sub store.PushSubscription, payload []byte, ttl time.Duration) (status int, err error)
}

// WebPushSender sends with VAPID through webpush-go.
type WebPushSender struct {
	PublicKey  string
	PrivateKey string
	Subject    string
	Client     *http.Client
}

// Send implements Sender.
func (w *WebPushSender) Send(ctx context.Context, sub store.PushSubscription, payload []byte, ttl time.Duration) (int, error) {
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{
		HTTPClient:      w.Client,
		Subscriber:      w.Subject,
		VAPIDPublicKey:  w.PublicKey,
		VAPIDPrivateKey: w.PrivateKey,
		TTL:             int(ttl.Seconds()),
		Urgency:         webpush.UrgencyHigh,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

// Settings are the notifier's tunables.
type Settings struct {
	TTL        time.Duration
	DailyLimit int
	Workers    int
	QueueSize  int
}

// Dispatcher evaluates followers and sends pushes off the request path.
type Dispatcher struct {
	store    *store.Store
	sender   Sender
	settings Settings
	log      *slog.Logger
	now      func() time.Time

	jobs chan string
	wg   sync.WaitGroup
	once sync.Once

	// busy counts jobs queued or running, so tests can wait for quiet.
	mu   sync.Mutex
	busy int
	idle *sync.Cond
}

// NewDispatcher builds a dispatcher. Call Start before Enqueue.
func NewDispatcher(st *store.Store, sender Sender, s Settings, log *slog.Logger, now func() time.Time) *Dispatcher {
	if s.Workers <= 0 {
		s.Workers = 2
	}
	if s.QueueSize <= 0 {
		s.QueueSize = 256
	}
	d := &Dispatcher{store: st, sender: sender, settings: s, log: log, now: now, jobs: make(chan string, s.QueueSize)}
	d.idle = sync.NewCond(&d.mu)
	return d
}

// Start launches the workers.
func (d *Dispatcher) Start() {
	for range d.settings.Workers {
		d.wg.Go(func() {
			for id := range d.jobs {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				d.process(ctx, id)
				cancel()
				d.done()
			}
		})
	}
}

// Enqueue schedules follower evaluation for a session. It never blocks: when
// the queue is full the job is dropped, and the next location update retries.
func (d *Dispatcher) Enqueue(sessionID string) {
	d.mu.Lock()
	d.busy++
	d.mu.Unlock()
	select {
	case d.jobs <- sessionID:
	default:
		d.log.Warn("notification queue full, dropping job")
		d.done()
	}
}

func (d *Dispatcher) done() {
	d.mu.Lock()
	d.busy--
	if d.busy == 0 {
		d.idle.Broadcast()
	}
	d.mu.Unlock()
}

// WaitIdle blocks until no jobs are queued or running.
func (d *Dispatcher) WaitIdle() {
	d.mu.Lock()
	for d.busy > 0 {
		d.idle.Wait()
	}
	d.mu.Unlock()
}

// Stop drains the queue and waits for workers, up to ctx's deadline.
func (d *Dispatcher) Stop(ctx context.Context) error {
	d.once.Do(func() { close(d.jobs) })
	finished := make(chan struct{})
	go func() { d.wg.Wait(); close(finished) }()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Dispatcher) process(ctx context.Context, sessionID string) {
	sess, vendor, err := d.store.SessionWithVendor(ctx, sessionID)
	if err != nil {
		d.log.Error("notify: load session", "err", err)
		return
	}
	if sess.State != "active" || sess.Cell == nil || vendor.Status != "approved" {
		return
	}
	followers, err := d.store.FollowersWithHome(ctx, vendor.ID)
	if err != nil {
		d.log.Error("notify: load followers", "err", err)
		return
	}
	now := d.now()
	for _, f := range followers {
		dist := geo.Haversine(*sess.Cell, f.Home)
		c := Candidate{
			SessionState:    sess.State,
			Muted:           f.Muted,
			Quiet:           quietFrom(f.Quiet),
			HasSubscription: f.SubscriptionCount > 0,
			DailyLimit:      d.settings.DailyLimit,
			DistanceMeters:  dist,
			RadiusMeters:    float64(f.RadiusM),
		}
		// Cheap checks first, without touching the log.
		if r := Decide(c, now); r != Send {
			d.log.Debug("notify: skip", "reason", string(r))
			continue
		}
		logID, reserved, err := d.store.ReserveNotification(ctx, f.ResidentID, vendor.ID, sess.ID, now, StartOfLocalDay(now),
			func(st store.NotificationState) bool {
				c.AlreadyNotified = st.AlreadyNotified
				c.SentToday = st.SentToday
				return Decide(c, now) == Send
			})
		if err != nil {
			d.log.Error("notify: reserve", "err", err)
			continue
		}
		if !reserved {
			continue
		}
		payload := Payload{
			Type:       "vendor_near",
			Title:      vendor.ShopName + " ada di dekat rumah",
			Body:       vendor.Goods + ". Jaraknya " + RoughDistance(dist) + " dari area rumah Anda.",
			VendorCode: vendor.Code,
			URL:        "/?v=" + vendor.Code,
			Tag:        "vendor-" + vendor.Code,
		}
		result := d.deliver(ctx, f.ResidentID, payload)
		if err := d.store.FinishNotification(ctx, logID, result); err != nil {
			d.log.Error("notify: finish log", "err", err)
		}
		d.log.Info("notification", "result", result, "vendor", vendor.Code)
	}
}

// RoughDistance is the distance text used in notifications.
func RoughDistance(m float64) string { return geo.RoughDistanceLabel(m) }

// deliver sends payload to every subscription of a resident. It returns "sent"
// when at least one push service accepted it, otherwise "failed".
func (d *Dispatcher) deliver(ctx context.Context, residentID string, p Payload) string {
	subs, err := d.store.PushSubscriptions(ctx, residentID)
	if err != nil {
		d.log.Error("notify: load subscriptions", "err", err)
		return "failed"
	}
	body, _ := json.Marshal(p)
	result := "failed"
	for _, sub := range subs {
		if d.SendOne(ctx, sub, body) {
			result = "sent"
		}
	}
	return result
}

// SendOne pushes body to one subscription, removing it if the push service
// says it is gone (404/410). It reports whether the push service accepted it.
func (d *Dispatcher) SendOne(ctx context.Context, sub store.PushSubscription, body []byte) bool {
	status, err := d.sender.Send(ctx, sub, body, d.settings.TTL)
	switch {
	case err != nil:
		d.log.Warn("push send failed", "err", safeErr(err))
		return false
	case status == http.StatusNotFound || status == http.StatusGone:
		if err := d.store.DeletePushSubscriptionByID(ctx, sub.ID); err != nil {
			d.log.Error("push: delete dead subscription", "err", err)
		}
		d.log.Info("push subscription removed", "status", status)
		return false
	case status >= 200 && status < 300:
		if err := d.store.MarkPushSuccess(ctx, sub.ID, d.now()); err != nil {
			d.log.Error("push: mark success", "err", err)
		}
		return true
	default:
		d.log.Warn("push service rejected message", "status", status)
		return false
	}
}

// TTL returns the configured push TTL.
func (d *Dispatcher) TTL() time.Duration { return d.settings.TTL }

// safeErr drops the URL from transport errors: push endpoints are capability
// URLs and must not end up in logs.
func safeErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Op + ": " + ue.Err.Error()
	}
	return err.Error()
}

func quietFrom(q *store.Quiet) *QuietHours {
	if q == nil {
		return nil
	}
	loc, err := time.LoadLocation(q.Timezone)
	if err != nil {
		loc = Jakarta
	}
	return &QuietHours{StartMinute: q.StartMinute, EndMinute: q.EndMinute, Location: loc}
}
