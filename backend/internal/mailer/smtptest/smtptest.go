// Package smtptest menyediakan server SMTP palsu untuk tes (tanpa TLS/auth):
// mencatat HELO/EHLO, MAIL FROM, RCPT TO, dan isi DATA, serta bisa diatur
// menolak tahap tertentu dengan balasan SMTP apa adanya (mis.
// "550 5.1.1 User unknown") agar klasifikasi galat go-mail diuji dengan galat
// asli, bukan tiruan.
package smtptest

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
)

// Message adalah satu transaksi SMTP yang diterima.
type Message struct {
	Helo string
	From string
	To   []string
	Data string // isi pesan (header + badan), CRLF
}

// Server adalah server SMTP palsu yang mendengar di 127.0.0.1.
type Server struct {
	Addr string

	mu       sync.Mutex
	enhanced bool
	replies  map[string]string // tahap (MAIL, RCPT, DATA) -> balasan; kosong = sukses
	helos    []string
	msgs     []Message
	l        net.Listener
}

// Start menjalankan server dan menutupnya di akhir tes. Server mengumumkan
// ENHANCEDSTATUSCODES (RFC 2034) kecuali SetEnhanced(false).
func Start(t testing.TB) *Server {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("smtptest: listen: %v", err)
	}
	s := &Server{Addr: l.Addr().String(), l: l, enhanced: true, replies: map[string]string{}}
	go s.serve()
	t.Cleanup(func() { _ = l.Close() })
	return s
}

// SetEnhanced mengatur pengumuman ENHANCEDSTATUSCODES.
func (s *Server) SetEnhanced(on bool) {
	s.mu.Lock()
	s.enhanced = on
	s.mu.Unlock()
}

// Reject mengatur balasan satu tahap: "MAIL", "RCPT", atau "DATA" (balasan
// setelah titik akhir DATA). reply kosong = kembali sukses.
func (s *Server) Reject(stage, reply string) {
	s.mu.Lock()
	s.replies[strings.ToUpper(stage)] = reply
	s.mu.Unlock()
}

// Messages mengembalikan salinan pesan yang sudah diterima utuh (DATA sukses).
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.msgs...)
}

// Helos mengembalikan semua nama HELO/EHLO yang diterima.
func (s *Server) Helos() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.helos...)
}

func (s *Server) reply(stage, ok string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.replies[stage]; r != "" {
		return r
	}
	return ok
}

func (s *Server) serve() {
	for {
		c, err := s.l.Accept()
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := bufio.NewWriter(c)
	send := func(lines ...string) bool {
		for _, l := range lines {
			if _, err := w.WriteString(l + "\r\n"); err != nil {
				return false
			}
		}
		return w.Flush() == nil
	}
	if !send("220 smtptest ESMTP") {
		return
	}
	var cur Message
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			s.mu.Lock()
			s.helos = append(s.helos, arg)
			enhanced := s.enhanced
			s.mu.Unlock()
			cur = Message{Helo: arg}
			if strings.EqualFold(verb, "HELO") {
				send("250 smtptest")
				continue
			}
			ext := []string{"250-smtptest", "250-8BITMIME"}
			if enhanced {
				ext = append(ext, "250-ENHANCEDSTATUSCODES")
			}
			send(append(ext, "250 SMTPUTF8")...)
		case "MAIL":
			rep := s.reply("MAIL", "250 2.1.0 OK")
			if strings.HasPrefix(rep, "250") {
				cur.From, cur.To = addrArg(arg), nil
			}
			send(rep)
		case "RCPT":
			rep := s.reply("RCPT", "250 2.1.5 OK")
			if strings.HasPrefix(rep, "250") {
				cur.To = append(cur.To, addrArg(arg))
			}
			send(rep)
		case "DATA":
			if !send("354 Mulai isi pesan; akhiri dengan <CRLF>.<CRLF>") {
				return
			}
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" || l == ".\n" {
					break
				}
				if strings.HasPrefix(l, "..") {
					l = l[1:]
				}
				b.WriteString(l)
			}
			rep := s.reply("DATA", "250 2.0.0 OK diterima")
			if strings.HasPrefix(rep, "250") {
				cur.Data = b.String()
				s.mu.Lock()
				s.msgs = append(s.msgs, cur)
				s.mu.Unlock()
			}
			send(rep)
		case "RSET", "NOOP":
			send("250 2.0.0 OK")
		case "QUIT":
			send("221 2.0.0 Sampai jumpa")
			return
		default:
			send("502 5.5.2 Perintah tidak dikenal")
		}
	}
}

// addrArg mengambil alamat dari "FROM:<a@b>" atau "TO:<a@b> ...".
func addrArg(arg string) string {
	if i := strings.IndexByte(arg, '<'); i >= 0 {
		if j := strings.IndexByte(arg[i:], '>'); j > 0 {
			return arg[i+1 : i+j]
		}
	}
	_, v, _ := strings.Cut(arg, ":")
	return strings.TrimSpace(v)
}
