package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"sort"
	"time"
)

// Write every byte, even if one Write is partial.
func writeFull(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)

		if err != nil {
			return err
		}

		if n == 0 {
			return io.ErrShortWrite
		}

		data = data[n:]
	}

	return nil
}

// Handle one client connection.
func handleConnection(c net.Conn) {
	defer c.Close()

	buf := make([]byte, 4)

	for {
		// Read exactly four bytes.
		_, err := io.ReadFull(c, buf)

		if err != nil {
			if err != io.EOF {
				log.Println("Read error:", err)
			}
			return
		}

		// Echo the same four bytes.
		err = writeFull(c, buf)

		if err != nil {
			log.Println("Write error:", err)
			return
		}
	}
}

// Start TCP server.
func runServer(addr string) {
	ln, err := net.Listen("tcp", addr)

	if err != nil {
		log.Fatal(err)
	}

	defer ln.Close()

	log.Println("TCP server listening on", addr)

	for {
		conn, err := ln.Accept()

		if err != nil {
			log.Println("Accept error:", err)
			continue
		}

		// Handle each client independently.
		go handleConnection(conn)
	}
}

// Start TCP client.
func runClient(addr string) {
	conn, err := net.Dial("tcp", addr)

	if err != nil {
		log.Fatal(err)
	}

	defer conn.Close()

	log.Println("Connected to", addr)

	var durations []time.Duration

	for i := 0; i < 20; i++ {

		// Record start time.
		start := time.Now()

		// Send four-byte ping.
		err := writeFull(conn, []byte("ping"))

		if err != nil {
			log.Fatal(err)
		}

		// Prepare four-byte response buffer.
		reply := make([]byte, 4)

		// Read exactly four bytes.
		_, err = io.ReadFull(conn, reply)

		if err != nil {
			log.Fatal(err)
		}

		// Validate the response.
		if string(reply) != "ping" {
			log.Fatal("unexpected response:", string(reply))
		}

		// Calculate RTT.
		d := time.Since(start)

		durations = append(durations, d)

		fmt.Printf("Ping %02d: %v\n", i+1, d)
	}

	// Sort all measurements.
	sort.Slice(durations, func(i, j int) bool {
		return durations[i] < durations[j]
	})

	// Calculate median.
	median := durations[len(durations)/2]

	// Calculate p95.
	index := int(
		math.Ceil(0.95*float64(len(durations))),
	) - 1

	p95 := durations[index]

	fmt.Println("\n--- RTT Statistics ---")
	fmt.Println("Median:", median)
	fmt.Println("p95:", p95)
}

// Program entry point.
func main() {

	mode := flag.String(
		"mode",
		"server",
		"server or client",
	)

	addr := flag.String(
		"addr",
		":9000",
		"server listen address or client target",
	)

	flag.Parse()

	switch *mode {

	case "server":
		runServer(*addr)

	case "client":
		runClient(*addr)

	default:
		log.Fatal("mode must be server or client")
	}
}
