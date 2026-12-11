package ras

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// RouterOSClient is a lightweight pure-Go client for MikroTik RouterOS Binary API (v6.43+ / v7+).
type RouterOSClient struct {
	conn net.Conn
	r    *bufio.Reader
	w    *bufio.Writer
}

// DialRouterOS connects and authenticates to a MikroTik RouterOS API endpoint (port 8728 or TLS 8729).
func DialRouterOS(ctx context.Context, host string, port int, useTLS bool, username, password string) (*RouterOSClient, error) {
	if port <= 0 {
		if useTLS {
			port = 8729
		} else {
			port = 8728
		}
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	dialer := &net.Dialer{Timeout: 5 * time.Second}

	var conn net.Conn
	var err error
	if useTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("connect RouterOS API %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))

	c := &RouterOSClient{
		conn: conn,
		r:    bufio.NewReader(conn),
		w:    bufio.NewWriter(conn),
	}

	// RouterOS 6.43+ / 7.x direct plaintext login (over TCP or TLS)
	_, err = c.Run("/login", "=name="+username, "=password="+password)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("RouterOS API login failed: %w", err)
	}
	return c, nil
}

func (c *RouterOSClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// Run executes a RouterOS API command and returns all !re reply maps.
func (c *RouterOSClient) Run(words ...string) ([]map[string]string, error) {
	for _, w := range words {
		if err := c.writeWord(w); err != nil {
			return nil, err
		}
	}
	if err := c.writeWord(""); err != nil { // end of sentence
		return nil, err
	}
	if err := c.w.Flush(); err != nil {
		return nil, err
	}

	var rows []map[string]string
	for {
		sentence, err := c.readSentence()
		if err != nil {
			return nil, err
		}
		if len(sentence) == 0 {
			continue
		}
		tag := sentence[0]
		attrs := parseAttrs(sentence[1:])
		switch tag {
		case "!re":
			rows = append(rows, attrs)
		case "!done":
			return rows, nil
		case "!trap":
			msg := attrs["message"]
			if msg == "" {
				msg = "RouterOS API trap"
			}
			return nil, errors.New(msg)
		case "!fatal":
			return nil, errors.New("RouterOS API fatal error")
		}
	}
}

func (c *RouterOSClient) writeWord(word string) error {
	b := []byte(word)
	l := len(b)
	var lenBytes []byte
	switch {
	case l < 0x80:
		lenBytes = []byte{byte(l)}
	case l < 0x4000:
		l |= 0x8000
		lenBytes = []byte{byte(l >> 8), byte(l)}
	case l < 0x200000:
		l |= 0xC00000
		lenBytes = []byte{byte(l >> 16), byte(l >> 8), byte(l)}
	case l < 0x10000000:
		l |= 0xE0000000
		lenBytes = []byte{byte(l >> 24), byte(l >> 16), byte(l >> 8), byte(l)}
	default:
		lenBytes = []byte{0xF0, byte(l >> 24), byte(l >> 16), byte(l >> 8), byte(l)}
	}
	if _, err := c.w.Write(lenBytes); err != nil {
		return err
	}
	if l > 0 {
		if _, err := c.w.Write(b); err != nil {
			return err
		}
	}
	return nil
}

func (c *RouterOSClient) readSentence() ([]string, error) {
	var words []string
	for {
		w, err := c.readWord()
		if err != nil {
			return nil, err
		}
		if w == "" {
			return words, nil
		}
		words = append(words, w)
	}
}

func (c *RouterOSClient) readWord() (string, error) {
	b0, err := c.r.ReadByte()
	if err != nil {
		return "", err
	}
	var length int
	switch {
	case b0&0x80 == 0x00:
		length = int(b0)
	case b0&0xC0 == 0x80:
		b1, err := c.r.ReadByte()
		if err != nil {
			return "", err
		}
		length = (int(b0&^0xC0) << 8) + int(b1)
	case b0&0xE0 == 0xC0:
		var rest [2]byte
		if _, err := io.ReadFull(c.r, rest[:]); err != nil {
			return "", err
		}
		length = (int(b0&^0xE0) << 16) + (int(rest[0]) << 8) + int(rest[1])
	case b0&0xF0 == 0xE0:
		var rest [3]byte
		if _, err := io.ReadFull(c.r, rest[:]); err != nil {
			return "", err
		}
		length = (int(b0&^0xF0) << 24) + (int(rest[0]) << 16) + (int(rest[1]) << 8) + int(rest[2])
	default:
		var rest [4]byte
		if _, err := io.ReadFull(c.r, rest[:]); err != nil {
			return "", err
		}
		length = (int(rest[0]) << 24) + (int(rest[1]) << 16) + (int(rest[2]) << 8) + int(rest[3])
	}

	if length == 0 {
		return "", nil
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(c.r, buf); err != nil {
		return "", err
	}
	return string(buf), nil
}

func parseAttrs(words []string) map[string]string {
	m := make(map[string]string, len(words))
	for _, w := range words {
		if strings.HasPrefix(w, "=") {
			w = w[1:]
			if idx := strings.IndexByte(w, '='); idx >= 0 {
				m[w[:idx]] = w[idx+1:]
			}
		}
	}
	return m
}
