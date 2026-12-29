package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"

	"github.com/stretchr/testify/require"
)

const (
	vpnLargeDataTimeout = 3 * time.Minute
	vpnLargeTCPPackets  = 1
	vpnLargeTCPSize     = 2048
)

type vpnCertificateBundle struct {
	caPath         string
	serverCertPath string
	serverKeyPath  string
	clientCertPath string
	clientKeyPath  string
}

func createVPNCertificateBundle(t *testing.T) vpnCertificateBundle {
	return createVPNCertificateBundleWithServerKeyUsage(t, x509.KeyUsageKeyEncipherment|x509.KeyUsageDigitalSignature)
}

func createVPNCertificateBundleWithServerKeyUsage(t *testing.T, serverKeyUsage x509.KeyUsage) vpnCertificateBundle {
	t.Helper()
	tempDir := t.TempDir()
	caKey, err := rsa.GenerateKey(rand.Reader, 3072)
	require.NoError(t, err)
	spkiASN1, err := x509.MarshalPKIXPublicKey(caKey.Public())
	require.NoError(t, err)
	var spki struct {
		Algorithm        pkix.AlgorithmIdentifier
		SubjectPublicKey asn1.BitString
	}
	_, err = asn1.Unmarshal(spkiASN1, &spki)
	require.NoError(t, err)
	subjectKeyID := sha1.Sum(spki.SubjectPublicKey.Bytes)
	caTemplate := &x509.Certificate{
		SerialNumber: randomSerialNumber(t),
		Subject: pkix.Name{
			Organization: []string{"sing-box VPN test CA"},
			CommonName:   "sing-box VPN test CA",
		},
		SubjectKeyId:          subjectKeyID[:],
		NotAfter:              time.Now().AddDate(1, 0, 0),
		NotBefore:             time.Now().Add(-time.Minute),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
	}
	caCertificate, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, caKey.Public(), caKey)
	require.NoError(t, err)
	caPath := filepath.Join(tempDir, "ca.crt")
	writePEMFile(t, caPath, "CERTIFICATE", caCertificate)
	serverCertPath, serverKeyPath := createVPNLeafCertificate(t, tempDir, "server", serverKeyUsage, x509.ExtKeyUsageServerAuth, caTemplate, caKey)
	clientCertPath, clientKeyPath := createVPNLeafCertificate(t, tempDir, "client", x509.KeyUsageKeyEncipherment|x509.KeyUsageDigitalSignature, x509.ExtKeyUsageClientAuth, caTemplate, caKey)
	return vpnCertificateBundle{
		caPath:         caPath,
		serverCertPath: serverCertPath,
		serverKeyPath:  serverKeyPath,
		clientCertPath: clientCertPath,
		clientKeyPath:  clientKeyPath,
	}
}

func createVPNLeafCertificate(t *testing.T, tempDir string, commonName string, keyUsage x509.KeyUsage, extendedKeyUsage x509.ExtKeyUsage, caTemplate *x509.Certificate, caKey *rsa.PrivateKey) (string, string) {
	t.Helper()
	leafKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	leafTemplate := &x509.Certificate{
		SerialNumber: randomSerialNumber(t),
		Subject: pkix.Name{
			Organization: []string{"sing-box VPN test"},
			CommonName:   commonName,
		},
		NotBefore: time.Now().Add(-time.Minute),
		NotAfter:  time.Now().AddDate(0, 1, 0),
		KeyUsage:  keyUsage,
		ExtKeyUsage: []x509.ExtKeyUsage{
			extendedKeyUsage,
		},
	}
	if extendedKeyUsage == x509.ExtKeyUsageServerAuth {
		leafTemplate.IPAddresses = append(leafTemplate.IPAddresses, net.ParseIP("127.0.0.1"))
		leafTemplate.DNSNames = append(leafTemplate.DNSNames, "localhost")
	}
	leafCertificate, err := x509.CreateCertificate(rand.Reader, leafTemplate, caTemplate, leafKey.Public(), caKey)
	require.NoError(t, err)
	certPath := filepath.Join(tempDir, commonName+".crt")
	keyPath := filepath.Join(tempDir, commonName+".key")
	writePEMFile(t, certPath, "CERTIFICATE", leafCertificate)
	privateKey, err := x509.MarshalPKCS8PrivateKey(leafKey)
	require.NoError(t, err)
	writePEMFile(t, keyPath, "PRIVATE KEY", privateKey)
	return certPath, keyPath
}

func writePEMFile(t *testing.T, path string, blockType string, bytes []byte) {
	t.Helper()
	content := pem.EncodeToMemory(&pem.Block{
		Type:  blockType,
		Bytes: bytes,
	})
	err := os.WriteFile(path, content, 0o600)
	require.NoError(t, err)
}

func reserveLoopbackTCPPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	tcpAddress := listener.Addr().(*net.TCPAddr)
	return uint16(tcpAddress.Port)
}

func reserveLoopbackUDPPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	udpAddress := listener.LocalAddr().(*net.UDPAddr)
	return uint16(udpAddress.Port)
}

func reserveEchoPort(t *testing.T) uint16 {
	t.Helper()
	for range 20 {
		tcpListener, err := net.Listen("tcp", ":0")
		require.NoError(t, err)
		tcpAddress := tcpListener.Addr().(*net.TCPAddr)
		port := uint16(tcpAddress.Port)
		udpListener, err := net.ListenPacket("udp", ":"+strconv.Itoa(int(port)))
		if err == nil {
			udpListener.Close()
			tcpListener.Close()
			return port
		}
		tcpListener.Close()
	}
	t.Fatal("reserve TCP and UDP echo port")
	return 0
}

func requireVPNEndpoint[T adapter.VPNEndpoint](t *testing.T, instance *box.Box, tag string) T {
	t.Helper()
	endpoint, loaded := instance.Outbound().Outbound(tag)
	require.True(t, loaded)
	vpnEndpoint, supported := endpoint.(T)
	require.True(t, supported)
	return vpnEndpoint
}

func waitForVPNState(t *testing.T, endpoint adapter.VPNEndpoint, expectedState string, timeout time.Duration) adapter.VPNStatus {
	t.Helper()
	timeoutChannel := time.After(timeout)
	for {
		updated := endpoint.StatusUpdated()
		status := endpoint.VPNStatus()
		state := status.State()
		if state == expectedState {
			return status
		}
		if state == adapter.VPNStateError || state == adapter.VPNStateConnected {
			t.Fatalf("%s endpoint reached %q while waiting for %q: %s", status.ProtocolName, state, expectedState, status.Error)
		}
		select {
		case <-updated:
		case <-timeoutChannel:
			t.Fatalf("timed out waiting for %s state %q, last state %q, last error %q", status.ProtocolName, expectedState, state, status.LastError)
		}
	}
}

func waitForVPNClientReady(t *testing.T, proxyPort uint16, echoPort uint16, tunnelAddress string) {
	t.Helper()
	closeEcho := startReadinessEcho(t, echoPort)
	defer closeEcho()
	waitForVPNRemoteReady(t, proxyPort, tunnelAddress, echoPort, 3*time.Minute)
}

func startReadinessEcho(t *testing.T, port uint16) func() {
	t.Helper()
	listener, err := listen("tcp", ":"+strconv.Itoa(int(port)))
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go echoTCPConnection(conn)
		}
	}()
	return func() {
		listener.Close()
		<-done
	}
}

func waitForVPNRemoteReady(t *testing.T, proxyPort uint16, tunnelAddress string, tunnelPort uint16, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		lastErr = probeVPNTCPWithTimeout(proxyPort, tunnelAddress, tunnelPort, 3*time.Second)
		if lastErr == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	require.NoError(t, lastErr)
}

func probeVPNTCPWithTimeout(proxyPort uint16, tunnelAddress string, tunnelPort uint16, timeout time.Duration) error {
	resultCh := make(chan error, 1)
	go func() {
		probeErr := probeVPNTCP(proxyPort, tunnelAddress, tunnelPort)
		resultCh <- probeErr
	}()
	select {
	case resultErr := <-resultCh:
		return resultErr
	case <-time.After(timeout):
		return E.New("timeout")
	}
}

func probeVPNTCP(proxyPort uint16, tunnelAddress string, tunnelPort uint16) error {
	dialer := socks.NewClient(N.SystemDialer, M.ParseSocksaddrHostPort("127.0.0.1", proxyPort), socks.Version5, "", "")
	destination := M.ParseSocksaddrHostPort(tunnelAddress, tunnelPort)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, N.NetworkTCP, destination)
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.SetDeadline(time.Now().Add(time.Second))
	if err != nil {
		return err
	}
	return writeAndReadEcho(conn, []byte("ready"))
}

func testRemoteEchoThroughSocks(t *testing.T, proxyPort uint16, destinationAddress string, destinationPort uint16) {
	t.Helper()
	dialer := socks.NewClient(N.SystemDialer, M.ParseSocksaddrHostPort("127.0.0.1", proxyPort), socks.Version5, "", "")
	destination := M.ParseSocksaddrHostPort(destinationAddress, destinationPort)
	err := testRemoteTCPEcho(t, dialer, destination)
	require.NoError(t, err)
	err = testRemoteUDPEcho(t, dialer, destination)
	require.NoError(t, err)
}

func testRemoteTCPEcho(t *testing.T, dialer *socks.Client, destination M.Socksaddr) error {
	t.Helper()
	conn, err := dialer.DialContext(context.Background(), N.NetworkTCP, destination)
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.SetDeadline(time.Now().Add(30 * time.Second))
	if err != nil {
		return err
	}
	err = writeAndReadEcho(conn, []byte("ping"))
	if err != nil {
		return err
	}
	payload := make([]byte, 64*1024)
	for i := range 100 {
		_, err = rand.Read(payload[1:])
		if err != nil {
			return err
		}
		payload[0] = byte(i)
		err = writeAndReadEcho(conn, payload)
		if err != nil {
			return err
		}
	}
	return nil
}

func testRemoteUDPEcho(t *testing.T, dialer *socks.Client, destination M.Socksaddr) error {
	t.Helper()
	conn, err := dialer.DialContext(context.Background(), N.NetworkUDP, destination)
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.SetDeadline(time.Now().Add(30 * time.Second))
	if err != nil {
		return err
	}
	err = writeAndReadPacketEcho(conn, []byte("ping"))
	if err != nil {
		return err
	}
	payload := make([]byte, 1500)
	for i := range 50 {
		_, err = rand.Read(payload[1:])
		if err != nil {
			return err
		}
		payload[0] = byte(i)
		err = writeAndReadPacketEcho(conn, payload)
		if err != nil {
			return err
		}
	}
	return nil
}

func writeAndReadEcho(conn net.Conn, payload []byte) error {
	_, err := conn.Write(payload)
	if err != nil {
		return err
	}
	response := make([]byte, len(payload))
	_, err = io.ReadFull(conn, response)
	if err != nil {
		return err
	}
	if !bytes.Equal(payload, response) {
		return E.New("unexpected TCP echo response")
	}
	return nil
}

func writeAndReadPacketEcho(conn net.Conn, payload []byte) error {
	_, err := conn.Write(payload)
	if err != nil {
		return err
	}
	response := make([]byte, len(payload)+512)
	n, err := conn.Read(response)
	if err != nil {
		return err
	}
	if !bytes.Equal(payload, response[:n]) {
		return E.New("unexpected UDP echo response")
	}
	return nil
}

func startHostEchoServers(t *testing.T, port uint16) {
	t.Helper()
	tcpListener, err := listen("tcp", ":"+strconv.Itoa(int(port)))
	require.NoError(t, err)
	udpConnection, err := listenPacket("udp", ":"+strconv.Itoa(int(port)))
	require.NoError(t, err)
	t.Cleanup(func() {
		tcpListener.Close()
		udpConnection.Close()
	})
	go func() {
		for {
			conn, acceptErr := tcpListener.Accept()
			if acceptErr != nil {
				return
			}
			go echoTCPConnection(conn)
		}
	}()
	go func() {
		buffer := make([]byte, 64*1024)
		for {
			n, address, readErr := udpConnection.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			_, _ = udpConnection.WriteTo(buffer[:n], address)
		}
	}()
}

func echoTCPConnection(conn net.Conn) {
	defer conn.Close()
	buffer := make([]byte, 64*1024)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			return
		}
		_, err = conn.Write(buffer[:n])
		if err != nil {
			return
		}
	}
}

func testSuitVPN(t *testing.T, proxyPort uint16, echoPort uint16, tunnelAddress string) {
	t.Helper()
	dialer := socks.NewClient(N.SystemDialer, M.ParseSocksaddrHostPort("127.0.0.1", proxyPort), socks.Version5, "", "")
	destination := M.ParseSocksaddrHostPort(tunnelAddress, echoPort)
	dialTCP := func() (net.Conn, error) {
		return dialer.DialContext(context.Background(), N.NetworkTCP, destination)
	}
	dialUDP := func() (net.PacketConn, error) {
		conn, err := dialer.DialContext(context.Background(), N.NetworkUDP, destination)
		if err != nil {
			return nil, err
		}
		return bufio.NewUnbindPacketConn(conn), nil
	}
	require.NoError(t, testVPNEchoWithConn(echoPort, dialTCP))
	require.NoError(t, testVPNEchoWithPacketConn(echoPort, dialUDP))
	require.NoError(t, testVPNLargeDataWithConn(echoPort, dialTCP))
}

func testVPNEchoWithConn(port uint16, dialTCP func() (net.Conn, error)) error {
	listener, err := listen("tcp", ":"+strconv.Itoa(int(port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	serverErrCh := make(chan error, 1)
	go func() {
		serverConn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverErrCh <- acceptErr
			return
		}
		defer serverConn.Close()
		deadlineErr := serverConn.SetDeadline(time.Now().Add(vpnLargeDataTimeout))
		if deadlineErr != nil {
			serverErrCh <- deadlineErr
			return
		}
		buffer := make([]byte, 4)
		_, readErr := io.ReadFull(serverConn, buffer)
		if readErr != nil {
			serverErrCh <- readErr
			return
		}
		_, writeErr := serverConn.Write(buffer)
		if writeErr != nil {
			serverErrCh <- writeErr
			return
		}
		serverErrCh <- nil
	}()
	conn, err := dialTCP()
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.SetDeadline(time.Now().Add(vpnLargeDataTimeout))
	if err != nil {
		return err
	}
	err = writeAndReadEcho(conn, []byte("ping"))
	if err != nil {
		return err
	}
	return <-serverErrCh
}

func testVPNEchoWithPacketConn(port uint16, listenUDP func() (net.PacketConn, error)) error {
	listener, err := listenPacket("udp", ":"+strconv.Itoa(int(port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	serverErrCh := make(chan error, 1)
	go func() {
		buffer := make([]byte, 1024)
		readCount, address, readErr := listener.ReadFrom(buffer)
		if readErr != nil {
			serverErrCh <- readErr
			return
		}
		_, writeErr := listener.WriteTo(buffer[:readCount], address)
		if writeErr != nil {
			serverErrCh <- writeErr
			return
		}
		serverErrCh <- nil
	}()
	packetConn, err := listenUDP()
	if err != nil {
		return err
	}
	defer packetConn.Close()
	remoteAddress := &net.UDPAddr{IP: localIP.AsSlice(), Port: int(port)}
	payload := []byte("ping")
	_, err = packetConn.WriteTo(payload, remoteAddress)
	if err != nil {
		return err
	}
	response := make([]byte, 1024)
	readCount, err := readVPNPacketWithTimeout(packetConn, response)
	if err != nil {
		return err
	}
	if !bytes.Equal(response[:readCount], payload) {
		return E.New("unexpected UDP echo response")
	}
	return <-serverErrCh
}

func testVPNLargeDataWithConn(port uint16, dialTCP func() (net.Conn, error)) error {
	listener, err := listen("tcp", ":"+strconv.Itoa(int(port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	serverErrCh := make(chan error, 1)
	go func() {
		serverConn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverErrCh <- acceptErr
			return
		}
		defer serverConn.Close()
		deadlineErr := serverConn.SetDeadline(time.Now().Add(vpnLargeDataTimeout))
		if deadlineErr != nil {
			serverErrCh <- deadlineErr
			return
		}
		buffer := make([]byte, vpnLargeTCPSize)
		for range vpnLargeTCPPackets {
			_, readErr := io.ReadFull(serverConn, buffer)
			if readErr != nil {
				serverErrCh <- readErr
				return
			}
			_, writeErr := serverConn.Write(buffer)
			if writeErr != nil {
				serverErrCh <- writeErr
				return
			}
		}
		serverErrCh <- nil
	}()
	conn, err := dialTCP()
	if err != nil {
		return err
	}
	defer conn.Close()
	err = conn.SetDeadline(time.Now().Add(vpnLargeDataTimeout))
	if err != nil {
		return err
	}
	response := make([]byte, vpnLargeTCPSize)
	for index := range vpnLargeTCPPackets {
		payload := make([]byte, vpnLargeTCPSize)
		payload[0] = byte(index)
		_, err = rand.Read(payload[1:])
		if err != nil {
			return err
		}
		_, err = conn.Write(payload)
		if err != nil {
			return err
		}
		_, err = io.ReadFull(conn, response)
		if err != nil {
			return err
		}
		if !bytes.Equal(response, payload) {
			return E.New("unexpected tcp large response")
		}
	}
	return <-serverErrCh
}

type vpnPacketReadResult struct {
	readCount int
	err       error
}

func readVPNPacketWithTimeout(packetConn net.PacketConn, buffer []byte) (int, error) {
	resultCh := make(chan vpnPacketReadResult, 1)
	go func() {
		readCount, _, readErr := packetConn.ReadFrom(buffer)
		resultCh <- vpnPacketReadResult{
			readCount: readCount,
			err:       readErr,
		}
	}()
	select {
	case result := <-resultCh:
		return result.readCount, result.err
	case <-time.After(vpnLargeDataTimeout):
		return 0, E.New("timeout")
	}
}

func newIPv4UDPPacket(source netip.AddrPort, destination netip.AddrPort, payload []byte) []byte {
	packet := make([]byte, header.IPv4MinimumSize+header.UDPMinimumSize+len(payload))
	ipHeader := header.IPv4(packet)
	ipHeader.Encode(&header.IPv4Fields{
		TotalLength: uint16(len(packet)),
		TTL:         64,
		Protocol:    uint8(header.UDPProtocolNumber),
		SrcAddr:     source.Addr(),
		DstAddr:     destination.Addr(),
	})
	ipHeader.SetChecksum(^ipHeader.CalculateChecksum())
	udpHeader := header.UDP(packet[header.IPv4MinimumSize:])
	udpHeader.Encode(&header.UDPFields{
		SrcPort: source.Port(),
		DstPort: destination.Port(),
		Length:  uint16(header.UDPMinimumSize + len(payload)),
	})
	copy(udpHeader.Payload(), payload)
	return packet
}
