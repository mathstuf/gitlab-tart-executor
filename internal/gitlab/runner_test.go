package gitlab

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

const runnerVersionOutput = `Version:      18.9.1
Git revision: abc12345
Git branch:   18-9-stable
GO version:   go1.24.2
Built:        2026-02-19T00:00:00Z
OS/Arch:      darwin/arm64
`

func TestParseRunnerVersion(t *testing.T) {
	for _, test := range []struct {
		name    string
		output  string
		version string
	}{
		{name: "release", output: runnerVersionOutput, version: "18.9.1"},
		{name: "boundary", output: "Version: 18.10.0\n", version: "18.10.0"},
		{name: "future major", output: "Version: 19.0.0\n", version: "19.0.0"},
		{name: "prerelease", output: "Version: 18.10.0-rc.1\n", version: "18.10.0-rc.1"},
		{name: "development", output: "Version: 18.10.0~pre.123.gabc123\n", version: "18.10.0-pre.123.gabc123"},
		{name: "login banner", output: "Welcome!\n" + runnerVersionOutput, version: "18.9.1"},
		{name: "whitespace", output: "  Version:\t18.9.1 \r\n", version: "18.9.1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			version, err := parseRunnerVersion(test.output)
			require.NoError(t, err)
			require.Equal(t, test.version, version.String())
		})
	}
}

func TestParseRunnerVersionErrors(t *testing.T) {
	for _, test := range []struct {
		name    string
		output  string
		message string
	}{
		{name: "empty", message: "Version field is missing"},
		{name: "missing field", output: "GO version: go1.24.2\n", message: "Version field is missing"},
		{name: "empty field", output: "Version:\n", message: `invalid version "": Invalid Semantic Version`},
		{name: "invalid field", output: "Version: unknown\n", message: `invalid version "unknown": Invalid Semantic Version`},
	} {
		t.Run(test.name, func(t *testing.T) {
			version, err := parseRunnerVersion(test.output)
			require.Nil(t, version)
			require.ErrorIs(t, err, ErrRunnerVersion)
			require.EqualError(t, err, "failed to determine GitLab Runner version: "+test.message)
		})
	}
}

func TestQueryRunnerVersion(t *testing.T) {
	for _, test := range []struct {
		name        string
		shell       string
		requestType string
	}{
		{name: "default shell", requestType: "shell"},
		{name: "configured shell", shell: "bash -l", requestType: "exec"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, requests := runnerVersionSSHClient(t, runnerVersionOutput, "", 0)

			version, err := QueryRunnerVersion(client, test.shell)
			require.NoError(t, err)
			require.Equal(t, "18.9.1", version.String())

			request := <-requests
			require.Equal(t, test.requestType, request.kind)
			require.Equal(t, test.shell, request.command)
			require.Equal(t, "gitlab-runner --version\n", request.stdin)
		})
	}
}

func TestQueryRunnerVersionCommandFailure(t *testing.T) {
	// Even apparently valid output must not be used when the command fails.
	client, _ := runnerVersionSSHClient(t, runnerVersionOutput, "gitlab-runner: command not found\n", 127)

	version, err := QueryRunnerVersion(client, "")
	require.Nil(t, version)
	require.ErrorIs(t, err, ErrRunnerVersion)

	var exitError *ssh.ExitError
	if !errors.As(err, &exitError) {
		t.Fatalf("unexpected error: %v", err)
	}
	require.Equal(t, 127, exitError.ExitStatus())
	require.Empty(t, exitError.Signal())
	require.Empty(t, exitError.Msg())
	require.EqualError(t, err, "failed to determine GitLab Runner version: query failed: "+
		`Process exited with status 127 (stderr: "gitlab-runner: command not found")`)
}

func TestQueryRunnerVersionInvalidOutput(t *testing.T) {
	client, _ := runnerVersionSSHClient(t, "not version output\n", "", 0)

	version, err := QueryRunnerVersion(client, "")
	require.Nil(t, version)
	require.ErrorIs(t, err, ErrRunnerVersion)
	require.EqualError(t, err, "failed to determine GitLab Runner version: Version field is missing")
}

type runnerVersionSSHRequest struct {
	kind    string
	command string
	stdin   string
}

func runnerVersionSSHClient(
	t *testing.T,
	stdout string,
	stderr string,
	exitStatus uint32,
) (*ssh.Client, <-chan runnerVersionSSHRequest) {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)

	serverConfig := &ssh.ServerConfig{NoClientAuth: true}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	requests := make(chan runnerVersionSSHRequest, 1)
	done := make(chan error, 1)

	go func() {
		done <- serveRunnerVersionSSH(listener, serverConfig, requests, stdout, stderr, exitStatus)
	}()

	conn, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	sshConn, channels, globalRequests, err := ssh.NewClientConn(conn, listener.Addr().String(), &ssh.ClientConfig{
		User:            "test",
		HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()),
	})
	require.NoError(t, err)

	client := ssh.NewClient(sshConn, channels, globalRequests)
	t.Cleanup(func() {
		_ = client.Close()
		require.NoError(t, <-done)
	})

	return client, requests
}

func serveRunnerVersionSSH(
	listener net.Listener,
	config *ssh.ServerConfig,
	observed chan<- runnerVersionSSHRequest,
	stdout string,
	stderr string,
	exitStatus uint32,
) error {
	conn, err := listener.Accept()
	if err != nil {
		return err
	}
	defer conn.Close()

	server, channels, globalRequests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return err
	}
	defer server.Close()

	go ssh.DiscardRequests(globalRequests)

	newChannel, ok := <-channels
	if !ok {
		return errors.New("SSH connection closed before opening a session")
	}
	if newChannel.ChannelType() != "session" {
		return fmt.Errorf("unexpected SSH channel type: %q", newChannel.ChannelType())
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		return err
	}
	defer channel.Close()

	request, ok := <-requests
	if !ok {
		return errors.New("SSH session closed before requesting a shell")
	}

	result := runnerVersionSSHRequest{kind: request.Type}
	if request.Type == "exec" {
		var payload struct{ Command string }
		if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
			return err
		}
		result.command = payload.Command
	}

	if err := request.Reply(true, nil); err != nil {
		return err
	}

	input, err := io.ReadAll(channel)
	if err != nil {
		return err
	}
	result.stdin = string(input)
	observed <- result

	if _, err := io.WriteString(channel, stdout); err != nil {
		return err
	}
	if _, err := io.WriteString(channel.Stderr(), stderr); err != nil {
		return err
	}

	_, err = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{exitStatus}))

	return err
}
