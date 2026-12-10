package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/httputil"
)

// SMTP sends through the customer's SMTP server. Port 465 speaks TLS from
// the first byte; any other port must offer STARTTLS, except on a loopback
// host, because a message carries codes that sign a user in.
type SMTP struct {
	// Dial is the hardened egress dialer (ADR 061).
	Dial     httputil.DialFunc
	Host     string
	Port     int
	Username string
	Password string
	// TLSConfig verifies the server's certificate; nil uses the system's roots.
	TLSConfig *tls.Config
}

// smtpTimeout bounds a whole delivery when the context sets no deadline.
const smtpTimeout = 30 * time.Second

// Send implements [Sender].
func (s SMTP) Send(ctx context.Context, msg Message) error {
	if err := msg.Validate(); err != nil {
		return err
	}
	from, _ := mail.ParseAddress(msg.From)
	to, _ := mail.ParseAddress(msg.To)
	data, err := buildMIME(msg)
	if err != nil {
		return err
	}

	address := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	conn, err := s.Dial(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("email: smtp: connect: %w", err)
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(smtpTimeout)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("email: smtp: %w", err)
	}

	tlsConfig := s.tlsConfig()
	implicitTLS := s.Port == 465
	if implicitTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("email: smtp: tls: %w", err)
		}
		conn = tlsConn
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return smtpError(err)
	}
	defer client.Close()
	if err := client.Hello("zitadel"); err != nil {
		return smtpError(err)
	}
	if !implicitTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsConfig); err != nil {
				return fmt.Errorf("email: smtp: starttls: %w", err)
			}
		} else if !isLoopback(conn.RemoteAddr()) {
			return errors.New("email: smtp: the server does not offer STARTTLS; use port 465 or a server that does")
		}
	}
	if s.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return smtpError(err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return smtpError(err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return smtpError(err)
	}
	writer, err := client.Data()
	if err != nil {
		return smtpError(err)
	}
	if _, err := writer.Write(data); err != nil {
		return smtpError(err)
	}
	if err := writer.Close(); err != nil {
		return smtpError(err)
	}
	return smtpError(client.Quit())
}

func (s SMTP) tlsConfig() *tls.Config {
	if s.TLSConfig != nil {
		config := s.TLSConfig.Clone()
		config.ServerName = s.Host
		return config
	}
	return &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
}

// smtpError keeps a server's reply code, so the event says what refused.
func smtpError(err error) error {
	if err == nil {
		return nil
	}
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		return &ProviderError{Provider: "smtp", Status: reply.Code, Detail: reply.Msg}
	}
	return fmt.Errorf("email: smtp: %w", err)
}

func isLoopback(addr net.Addr) bool {
	tcp, ok := addr.(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}

// buildMIME writes msg as an RFC 5322 message: text and HTML as
// multipart/alternative, each quoted-printable.
func buildMIME(msg Message) ([]byte, error) {
	from, _ := mail.ParseAddress(msg.From)
	to, _ := mail.ParseAddress(msg.To)
	var buf bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&buf, "%s: %s\r\n", name, value) }
	header("From", from.String())
	header("To", to.String())
	header("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+randomToken()+"@"+domainOf(from.Address)+">")
	header("MIME-Version", "1.0")

	boundary := "zitadel-" + randomToken()
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	buf.WriteString("\r\n")
	for _, part := range []struct{ kind, body string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		if part.body == "" {
			continue
		}
		fmt.Fprintf(&buf, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", boundary, part.kind)
		qp := quotedprintable.NewWriter(&buf)
		if _, err := qp.Write([]byte(strings.ReplaceAll(part.body, "\n", "\r\n"))); err != nil {
			return nil, err
		}
		if err := qp.Close(); err != nil {
			return nil, err
		}
		buf.WriteString("\r\n")
	}
	fmt.Fprintf(&buf, "--%s--\r\n", boundary)
	return buf.Bytes(), nil
}

func randomToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func domainOf(address string) string {
	if at := strings.LastIndexByte(address, '@'); at >= 0 {
		return address[at+1:]
	}
	return "zitadel"
}
