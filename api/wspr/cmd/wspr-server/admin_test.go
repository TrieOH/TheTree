package main

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"

	"wspr/errs"
	"wspr/internal/features/admin"
	"wspr/internal/names"

	"github.com/stretchr/testify/require"
)

func TestPrompterReadsPipedAnswers(t *testing.T) {
	p := prompter{in: bufio.NewReader(strings.NewReader("sophia@example.com\r\nsophia")), out: io.Discard}
	email, err := p.line("Email: ")
	require.NoError(t, err)
	require.Equal(t, "sophia@example.com", email)
	handle, err := p.line("Handle: ")
	require.NoError(t, err)
	require.Equal(t, "sophia", handle)
	_, err = p.line("Password: ")
	require.ErrorIs(t, err, io.EOF)
}

func TestPrompterReasksInteractively(t *testing.T) {
	var out bytes.Buffer
	answers := strings.Join([]string{
		"",
		"not-an-email",
		"sophia@example.com",
		"",
		"BAD!",
		"sophia",
		"short",
		"twelve-chars!",
		"different-one!",
		"twelve-chars!",
		"twelve-chars!",
		"",
	}, "\n")
	p := prompter{
		in:          bufio.NewReader(strings.NewReader(answers)),
		out:         &out,
		interactive: true,
	}
	email, err := p.askUntil("Email: ", admin.CheckEmail)
	require.NoError(t, err)
	require.Equal(t, "sophia@example.com", email)

	handle, err := p.askUntil("Handle: ", names.CheckHandle)
	require.NoError(t, err)
	require.Equal(t, "sophia", handle)

	password, err := p.newPassword()
	require.NoError(t, err)
	require.Equal(t, "twelve-chars!", password)
	require.Contains(t, out.String(), "Password (at least 12 characters): ")
	require.Contains(t, out.String(), errs.ErrInvalidEmail.Error())
	require.Contains(t, out.String(), errs.ErrInvalidHandle.Error())
	require.Contains(t, out.String(), errs.ErrPasswordTooShort.Error())
	require.Contains(t, out.String(), errPasswordsDiffer.Error())
}

func TestPrompterStopsOnBadPipedInput(t *testing.T) {
	p := prompter{in: bufio.NewReader(strings.NewReader("short\n")), out: io.Discard}
	_, err := p.newPassword()
	require.ErrorIs(t, err, errs.ErrPasswordTooShort)

	p = prompter{in: bufio.NewReader(strings.NewReader("\n")), out: io.Discard}
	_, err = p.askUntil("Handle: ", names.CheckHandle)
	require.ErrorIs(t, err, errs.ErrInvalidHandle)
}

func TestAdminRefusesUnknownCommands(t *testing.T) {
	for _, args := range [][]string{nil, {"delete"}, {"create", "--password=x"}} {
		require.Error(t, runAdmin(t.Context(), args))
	}
}
