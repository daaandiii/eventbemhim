package mq

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// ErrNotConfigured dikembalikan bila AMQP_URL kosong.
var ErrNotConfigured = errors.New("mq: AMQP_URL belum diisi")

// Conn adalah koneksi AMQP yang diawasi supervisor manual: reconnect dengan
// backoff, OnConnect (mis. deklarasi topologi) tiap kali tersambung, dan
// pelacakan connection.blocked.
type Conn struct {
	url       string
	name      string
	log       *slog.Logger
	onConnect func(*amqp.Connection) error

	mu      sync.Mutex
	conn    *amqp.Connection
	ready   chan struct{}
	blocked atomic.Bool
	up      atomic.Bool
}

// Dial memulai supervisor koneksi di latar dan langsung kembali. Koneksi
// ditutup saat ctx selesai. url kosong menghasilkan Conn yang Get-nya selalu
// ErrNotConfigured.
func Dial(ctx context.Context, url, name string, log *slog.Logger, onConnect func(*amqp.Connection) error) *Conn {
	if log == nil {
		log = slog.Default()
	}
	c := &Conn{url: url, name: name, log: log, onConnect: onConnect, ready: make(chan struct{})}
	if url != "" {
		go c.supervise(ctx)
	}
	return c
}

// Configured melaporkan apakah AMQP_URL terisi.
func (c *Conn) Configured() bool { return c.url != "" }

// Up melaporkan apakah koneksi sedang tersambung.
func (c *Conn) Up() bool { return c.up.Load() }

// Blocked melaporkan apakah broker sedang mengirim connection.blocked
// (alarm memori/disk). Publisher tidak boleh publish selama blocked.
func (c *Conn) Blocked() bool { return c.blocked.Load() }

// Get menunggu sampai koneksi tersedia (atau ctx selesai).
func (c *Conn) Get(ctx context.Context) (*amqp.Connection, error) {
	if c.url == "" {
		return nil, ErrNotConfigured
	}
	for {
		c.mu.Lock()
		conn, ready := c.conn, c.ready
		c.mu.Unlock()
		if conn != nil && !conn.IsClosed() {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
		}
	}
}

func (c *Conn) supervise(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		conn, err := amqp.DialConfig(c.url, amqp.Config{
			Heartbeat:  10 * time.Second,
			Properties: amqp.Table{"connection_name": c.name},
		})
		if err == nil && c.onConnect != nil {
			if err = c.onConnect(conn); err != nil {
				_ = conn.Close()
			}
		}
		if err != nil {
			// Pesan galat amqp091 tidak memuat password URL.
			c.log.Warn("koneksi RabbitMQ gagal, mencoba lagi", slog.String("conn", c.name),
				slog.String("error", err.Error()), slog.Duration("retry_in", backoff))
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		closed := conn.NotifyClose(make(chan *amqp.Error, 1))
		blocked := conn.NotifyBlocked(make(chan amqp.Blocking, 4))
		c.mu.Lock()
		c.conn = conn
		close(c.ready)
		c.mu.Unlock()
		c.up.Store(true)
		c.log.Info("RabbitMQ tersambung", slog.String("conn", c.name))

	wait:
		for {
			select {
			case <-ctx.Done():
				_ = conn.Close()
				c.up.Store(false)
				return
			case b := <-blocked:
				c.blocked.Store(b.Active)
				if b.Active {
					c.log.Warn("broker memblokir publish", slog.String("conn", c.name), slog.String("reason", b.Reason))
				}
			case e := <-closed:
				msg := "ditutup"
				if e != nil {
					msg = e.Error()
				}
				c.log.Warn("koneksi RabbitMQ terputus", slog.String("conn", c.name), slog.String("error", msg))
				break wait
			}
		}
		c.up.Store(false)
		c.blocked.Store(false)
		c.mu.Lock()
		c.conn = nil
		c.ready = make(chan struct{})
		c.mu.Unlock()
	}
}
