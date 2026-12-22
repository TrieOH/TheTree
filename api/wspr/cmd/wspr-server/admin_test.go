package main

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrompterReadsPipedAnswers(t *testing.T) {
	p := prompter{in: bufio.NewReader(strings.NewReader("sophia@example.com\r\nsophia"))}
	email, err := p.line("Email: ")
	require.NoError(t, err)
	require.Equal(t, "sophia@example.com", email)
	handle, err := p.line("Handle: ")
	require.NoError(t, err)
	require.Equal(t, "sophia", handle)
	_, err = p.line("Password: ")
	require.ErrorIs(t, err, io.EOF)
}

func TestAdminRefusesUnknownCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"delete"}, {"create", "--password=x"}} {
		require.Error(t, runAdmin(t.Context(), args))
	}
}
